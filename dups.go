package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Package is one library inside a Python environment or node_modules.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Size    int64  `json:"size"`
	dir     string // where it is
	largest string // its biggest file inside dir, to see whether copies share space
}

// Dup is one thing that is stored more than once.
type Dup struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // model, python or npm
	Name   string `json:"name"`
	Size   int64  `json:"size"`  // of one copy
	Extra  int64  `json:"extra"` // what the other copies take
	Copies []Copy `json:"copies"`
}

type Copy struct {
	Item string `json:"item"` // id of the item that holds it
	Path string `json:"path"`
	Size int64  `json:"size"`
}

const (
	bigFile    = 20 << 20 // smaller model files are not compared
	bigPackage = 5 << 20
)

// pythonPackages reads the RECORD file every installer writes: one line per
// file, with its size. Nothing it says is opened or run.
func pythonPackages(site string) []Package {
	var out []Package
	for _, d := range glob(site, "*.dist-info") {
		name, ver, ok := strings.Cut(strings.TrimSuffix(filepath.Base(d), ".dist-info"), "-")
		if !ok {
			continue
		}
		p := Package{Name: name, Version: ver, dir: site}
		if raw, err := readPlain(site, filepath.Join(filepath.Base(d), "RECORD")); err == nil {
			r := csv.NewReader(bytes.NewReader(raw))
			r.FieldsPerRecord, r.LazyQuotes, r.ReuseRecord = -1, true, true
			var top int64
			for {
				line, err := r.Read()
				if err != nil {
					break
				}
				if len(line) < 3 {
					continue
				}
				n, _ := strconv.ParseInt(line[2], 10, 64)
				if n <= 0 || n > 1<<40 {
					continue
				}
				p.Size += n
				if n > top && filepath.IsLocal(line[0]) {
					top, p.largest = n, filepath.FromSlash(line[0])
				}
			}
		}
		out = append(out, p)
	}
	return out
}

// readPlain reads a small file, but not through a link, because a package may
// hold a link that leads to another computer.
func readPlain(base, rel string) ([]byte, error) {
	p, err := below(base, rel)
	if err != nil {
		return nil, err
	}
	return readSmall(p)
}

func npmVersion(dir string) string {
	var pkg struct{ Version string }
	if raw, err := readPlain(dir, "package.json"); err == nil {
		json.Unmarshal(raw, &pkg)
	}
	return pkg.Version
}

type copyOf struct {
	Copy
	pkg Package
}

func (s *scanner) duplicates(items []*Item) []Dup {
	groups := map[string][]copyOf{} // kind, name and version -> copies
	for _, it := range items {
		kind := "python"
		if it.Category == CatNode {
			kind = "npm"
		}
		for _, p := range it.Packages {
			if p.Size >= bigPackage && p.Version != "" {
				k := kind + "\x00" + p.Name + " " + p.Version
				groups[k] = append(groups[k], copyOf{Copy{it.ID, it.Path, p.Size}, p})
			}
		}
	}
	out := []Dup{}
	for k, l := range groups {
		kind, name, _ := strings.Cut(k, "\x00")
		if l = separate(l); len(l) > 1 {
			out = append(out, newDup(kind, name, l))
		}
	}
	out = append(out, s.sameModels(items)...)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Extra > out[j].Extra || out[i].Extra == out[j].Extra && out[i].ID < out[j].ID
	})
	return out[:min(len(out), 200)]
}

func newDup(kind, name string, l []copyOf) Dup {
	sort.Slice(l, func(i, j int) bool { return l[i].Path < l[j].Path })
	d := Dup{Kind: kind, Name: name}
	for _, c := range l {
		d.Copies = append(d.Copies, c.Copy)
		d.Size = max(d.Size, c.Size)
		d.Extra += c.Size
	}
	d.Extra -= d.Size
	d.ID = idOf(kind + name + l[0].Path)
	return d
}

// separate leaves out copies that share their space with another folder, as uv
// and pnpm arrange with hard links.
func separate(l []copyOf) []copyOf {
	if len(l) < 2 {
		return nil
	}
	var out []copyOf
	for _, c := range l {
		file := largestFile(c.pkg.dir)
		if c.pkg.largest != "" {
			file, _ = below(c.pkg.dir, c.pkg.largest)
		}
		if file == "" || linkCount(file) < 2 {
			out = append(out, c)
		}
	}
	return out
}

func largestFile(dir string) string {
	var best string
	var top int64
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil && fi.Size() > top {
				best, top = p, fi.Size()
			}
		}
		return nil
	})
	return best
}

// sameModels finds model and data files with the same content. Files of equal
// size are compared by samples here, and in full before the window offers to
// remove one.
func (s *scanner) sameModels(items []*Item) []Dup {
	bySize := map[int64][]copyOf{}
	seen := map[string]bool{}
	add := func(it *Item, p string, fi fs.FileInfo) {
		if fi.Mode().IsRegular() && fi.Size() >= bigFile && !cloudOnly(fi) && !seen[key(p)] {
			seen[key(p)] = true
			bySize[fi.Size()] = append(bySize[fi.Size()], copyOf{Copy: Copy{it.ID, p, fi.Size()}})
		}
	}
	for _, it := range items {
		if it.Category != CatModels || s.stopFlag.Load() {
			continue
		}
		roots := []string{it.Path}
		if it.Via == viaOllama {
			roots = it.blobs
		}
		skip := map[string]bool{}
		for _, d := range it.skip {
			skip[key(d)] = true
		}
		for _, root := range roots {
			filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if s.stopFlag.Load() {
					return filepath.SkipAll
				}
				if d.IsDir() {
					if skip[key(p)] {
						return filepath.SkipDir
					}
				} else if fi, err := d.Info(); err == nil {
					add(it, p, fi)
				}
				return nil
			})
		}
	}
	var out []Dup
	for size, l := range bySize {
		if len(l) < 2 {
			continue
		}
		same := map[string][]copyOf{}
		var infos []fs.FileInfo
	next:
		for _, c := range l {
			if s.stopFlag.Load() {
				return nil
			}
			fi, err := os.Lstat(c.Path)
			if err != nil {
				continue
			}
			for _, o := range infos { // two names for one file take space once
				if os.SameFile(o, fi) {
					continue next
				}
			}
			infos = append(infos, fi)
			if h := sample(c.Path, size); h != "" {
				same[h] = append(same[h], c)
			}
		}
		for _, l := range same {
			if len(l) > 1 {
				out = append(out, newDup("model", modelName(items, l), l))
			}
		}
	}
	return out
}

// modelName is the shortest name of the items that hold a copy.
func modelName(items []*Item, l []copyOf) string {
	name := ""
	for _, c := range l {
		for _, it := range items {
			if it.ID == c.Item && (name == "" || len(it.Name) < len(name)) {
				name = it.Name
			}
		}
	}
	return name
}

func sample(path string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	const parts, chunk = 12, 128 << 10
	h, buf := sha256.New(), make([]byte, chunk)
	for i := int64(0); i < parts; i++ {
		n, err := f.ReadAt(buf, (size-chunk)*i/(parts-1))
		if n < chunk && err != nil {
			return ""
		}
		h.Write(buf[:n])
	}
	return string(h.Sum(nil))
}

// identical reads every byte of the files and reports whether they all match.
func identical(ctx context.Context, paths []string) (bool, error) {
	files := make([]*os.File, 0, len(paths))
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	for _, p := range paths {
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() || cloudOnly(fi) {
			return false, errors.New("a copy has moved or changed; scan again")
		}
		f, err := os.Open(p)
		if err != nil {
			return false, errors.New("one of the copies can't be opened")
		}
		files = append(files, f)
	}
	a, b := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		n, err := io.ReadFull(files[0], a)
		end := err == io.EOF || err == io.ErrUnexpectedEOF
		if err != nil && !end {
			return false, err
		}
		for _, f := range files[1:] {
			m, err := io.ReadFull(f, b)
			if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				return false, err
			}
			if m != n || !bytes.Equal(a[:n], b[:m]) {
				return false, nil
			}
		}
		if end {
			return true, nil
		}
	}
}

var digestForm = regexp.MustCompile(`^sha256:[0-9A-Za-z]+$`)

// blobPath is where Ollama keeps a layer. The digest comes from a file, so
// anything that isn't a plain hash is ignored.
func blobPath(dir, digest string) string {
	if !digestForm.MatchString(digest) {
		return ""
	}
	return filepath.Join(dir, "blobs", strings.Replace(digest, ":", "-", 1))
}
