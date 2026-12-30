package scanner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

const (
	bigFile    = 20 << 20 // smaller model files are not compared
	bigPackage = 5 << 20
)

type copyOf struct {
	model.Copy
	pkg model.Package
}

func (s *Scanner) duplicates(items []*model.Item) []model.Dup {
	groups := map[string][]copyOf{} // kind, name and version -> copies
	for _, it := range items {
		kind := "python"
		if it.Category == model.CatNode {
			kind = "npm"
		}
		for _, p := range it.Packages {
			if p.Size >= bigPackage && p.Version != "" {
				k := kind + "\x00" + p.Name + " " + p.Version
				groups[k] = append(groups[k], copyOf{model.Copy{Item: it.ID, Path: it.Path, Size: p.Size}, p})
			}
		}
	}
	out := []model.Dup{}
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

func newDup(kind, name string, l []copyOf) model.Dup {
	sort.Slice(l, func(i, j int) bool { return l[i].Path < l[j].Path })
	d := model.Dup{Kind: kind, Name: name}
	for _, c := range l {
		d.Copies = append(d.Copies, c.Copy)
		d.Size = max(d.Size, c.Size)
		d.Extra += c.Size
	}
	d.Extra -= d.Size
	d.ID = model.ItemID(kind + name + l[0].Path)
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
		file := largestFile(c.pkg.Dir)
		if c.pkg.Largest != "" {
			file, _ = system.Below(c.pkg.Dir, c.pkg.Largest)
		}
		if file == "" || system.LinkCount(file) < 2 {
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
func (s *Scanner) sameModels(items []*model.Item) []model.Dup {
	bySize := map[int64][]copyOf{}
	seen := map[string]bool{}
	add := func(it *model.Item, p string, fi fs.FileInfo) {
		if fi.Mode().IsRegular() && fi.Size() >= bigFile && !system.CloudOnly(fi) && !seen[system.Key(p)] {
			seen[system.Key(p)] = true
			bySize[fi.Size()] = append(bySize[fi.Size()], copyOf{Copy: model.Copy{Item: it.ID, Path: p, Size: fi.Size()}})
		}
	}
	for _, it := range items {
		if it.Category != model.CatModels || s.StopFlag.Load() {
			continue
		}
		roots := []string{it.Path}
		if it.Via == model.ViaOllama {
			roots = it.Blobs
		}
		skip := map[string]bool{}
		for _, d := range it.Skip {
			skip[system.Key(d)] = true
		}
		for _, root := range roots {
			filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if s.StopFlag.Load() {
					return filepath.SkipAll
				}
				if d.IsDir() {
					if skip[system.Key(p)] {
						return filepath.SkipDir
					}
				} else if fi, err := d.Info(); err == nil {
					add(it, p, fi)
				}
				return nil
			})
		}
	}
	var out []model.Dup
	for size, l := range bySize {
		if len(l) < 2 {
			continue
		}
		same := map[string][]copyOf{}
		var infos []fs.FileInfo
	next:
		for _, c := range l {
			if s.StopFlag.Load() {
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
func modelName(items []*model.Item, l []copyOf) string {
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

// Identical reads every byte of the files and reports whether they all match.
func Identical(ctx context.Context, paths []string) (bool, error) {
	files := make([]*os.File, 0, len(paths))
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	for _, p := range paths {
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() || system.CloudOnly(fi) {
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
