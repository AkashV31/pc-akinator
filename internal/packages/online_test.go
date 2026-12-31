package packages

import (
	"context"
	"os"
	"testing"
)

// TestOnline asks the real registries and the real list of harmful packages,
// to notice when an answer changes its form. It installs nothing.
func TestOnline(t *testing.T) {
	if os.Getenv("PC_AKINATOR_ONLINE") == "" {
		t.Skip("set PC_AKINATOR_ONLINE=1 to ask the real registries")
	}
	ctx := context.Background()
	// Versions that were taken over by attackers in the past.
	for kind, l := range map[string][]Want{Npm: {{"debug", "4.4.2"}, {"chalk", "5.6.1"}, {"event-stream", "3.3.6"}}, Python: {{"ultralytics", "8.3.41"}, {"num2words", "0.5.15"}}} {
		bad, err := problems(ctx, kind, l)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for w, p := range bad {
			for _, x := range p {
				t.Log(kind, w, x.ID, x.Malware, x.Title)
				if x.Malware {
					found++
				}
			}
		}
		if found == 0 {
			t.Error("no harmful version was recognised for", kind)
		}
		ok, err := malware(ctx, kind, []Want{map[string]Want{Npm: {"lodash", "4.17.21"}, Python: {"requests", "2.32.3"}}[kind]})
		if err != nil || len(ok) != 0 {
			t.Error("a good package was called harmful:", ok, err)
		}
	}
	// Old versions with problems that were fixed later, and one with many of them.
	for kind, l := range map[string][]Want{Npm: {{"lodash", "4.17.20"}, {"next", "15.1.0"}}, Python: {{"requests", "2.31.0"}, {"Django", "3.2.0"}, {"tensorflow", "2.4.0"}}} {
		bad, err := problems(ctx, kind, l)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range l {
			fixed := 0
			for _, p := range bad[w] {
				if p.Malware {
					t.Error(w, "called harmful:", p.ID)
				}
				if p.Fixed != "" {
					fixed++
				}
			}
			t.Log(kind, w, len(bad[w]), "problems,", fixed, "with a fix")
			if fixed == 0 {
				t.Error(w, "no fix was found:", bad[w])
			}
		}
	}
	for _, x := range []struct{ kind, name, version, from string }{{Python, "requests", "2.34.2", "github.com/psf/requests"}, {Npm, "esbuild", "0.28.2", "github.com/evanw/esbuild"}} {
		info, err := Lookup(ctx, x.kind, x.name, "3.13.1")
		if err != nil {
			t.Fatal(err)
		}
		r := info.release(x.version)
		if info.Summary == "" || info.First.IsZero() || info.Best() == nil || r == nil || r.Time.IsZero() || r.NoFit != "" {
			t.Errorf("%s: %+v %+v", x.name, info.Best(), r)
			continue
		}
		if got := publisher(ctx, x.kind, x.name, r); got != x.from {
			t.Error(x.name, "publisher:", got)
		}
		t.Log(x.name, info.Best().Version, info.First)
	}
	t.Log("downloads of lodash last week:", downloads(ctx, "lodash"))
}
