package scanner

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// pythonPackages reads the RECORD file every installer writes: one line per
// file, with its size. Nothing it says is opened or run.
func pythonPackages(site string) []model.Package {
	var out []model.Package
	for _, d := range system.Glob(site, "*.dist-info") {
		name, ver, ok := strings.Cut(strings.TrimSuffix(filepath.Base(d), ".dist-info"), "-")
		if !ok {
			continue
		}
		p := model.Package{Name: name, Version: ver, Dir: site}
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
					top, p.Largest = n, filepath.FromSlash(line[0])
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
	p, err := system.Below(base, rel)
	if err != nil {
		return nil, err
	}
	return system.ReadSmall(p)
}

// npmVersions reads the versions from the list that npm keeps in node_modules,
// so that not every package has to be opened. Like npm, it ignores the list for
// a folder that changed after it was written.
func npmVersions(modules string) func(name string, d fs.DirEntry) string {
	var lock lockList
	raw, err := readPlain(modules, ".package-lock.json")
	fi, err2 := os.Lstat(filepath.Join(modules, ".package-lock.json"))
	if err != nil || err2 != nil || json.Unmarshal(raw, &lock) != nil {
		return func(string, fs.DirEntry) string { return "" }
	}
	return func(name string, d fs.DirEntry) string {
		if own, err := d.Info(); err != nil || own.ModTime().After(fi.ModTime()) {
			return ""
		}
		return lock.Packages["node_modules/"+name].Version
	}
}

type lockList struct {
	Packages map[string]struct{ Version string }
}

func npmVersion(dir string) string {
	var pkg struct{ Version string }
	if raw, err := readPlain(dir, "package.json"); err == nil {
		json.Unmarshal(raw, &pkg)
	}
	return pkg.Version
}
