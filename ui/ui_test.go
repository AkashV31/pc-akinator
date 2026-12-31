package ui

import (
	"io/fs"
	"regexp"
	"testing"
)

// The scripts share one space for names, so a second function with the same
// name would silently replace the first.
func TestNamesAreUsedOnce(t *testing.T) {
	starts := regexp.MustCompile(`(?m)^(?:async )?function (\w+)|^(?:const|let) (\w+)`)
	at := map[string]string{}
	fs.WalkDir(Files, "js", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, _ := Files.ReadFile(name)
		for _, m := range starts.FindAllSubmatch(body, -1) {
			n := string(m[1]) + string(m[2])
			if at[n] != "" {
				t.Errorf("%s is in both %s and %s", n, at[n], name)
			}
			at[n] = name
		}
		return nil
	})
	if len(at) < 50 {
		t.Error("only found", len(at))
	}
}
