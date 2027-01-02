package ui

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The drawings become part of the page, so they may hold shapes and nothing else.
func TestLogos(t *testing.T) {
	f, err := Files.Open("logos/logos.svg")
	if err != nil {
		t.Fatal(err)
	}
	ok := map[string]bool{}
	for _, n := range strings.Fields("svg symbol path g defs use mask clipPath circle ellipse linearGradient radialGradient stop filter feFlood feBlend feGaussianBlur feColorMatrix feOffset") {
		ok[n] = true
	}
	drawn := map[string]bool{}
	for d := xml.NewDecoder(f); ; {
		tok, err := d.Token()
		if err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		el, is := tok.(xml.StartElement)
		if !is {
			continue
		}
		if !ok[el.Name.Local] {
			t.Error("unexpected element", el.Name.Local)
		}
		for _, a := range el.Attr {
			n := strings.ToLower(a.Name.Local)
			if strings.HasPrefix(n, "on") || n == "style" || n == "href" && !strings.HasPrefix(a.Value, "#") {
				t.Error("unexpected attribute", a.Name.Local, a.Value)
			}
			if el.Name.Local == "symbol" && n == "id" {
				drawn[strings.TrimPrefix(a.Value, "logo-")] = true
			}
		}
	}
	js, _ := Files.ReadFile("js/logos.js")
	used := map[string]bool{}
	apps := map[string]string{}
	for _, line := range strings.Split(string(js), "\n") {
		if !strings.HasPrefix(line, "const LOGOS") && !strings.HasPrefix(line, "const IMAGES") {
			continue
		}
		for _, m := range regexp.MustCompile(`(?:'([^']+)'|(\w+)): '(\w+)'`).FindAllStringSubmatch(line, -1) {
			used[m[3]] = true
			if !drawn[m[3]] {
				t.Error("no drawing for", m[0])
			}
			if strings.HasPrefix(line, "const LOGOS") {
				apps[m[1]+m[2]] = m[3]
			}
		}
	}
	for n := range drawn {
		if !used[n] {
			t.Error("never shown:", n)
		}
	}
	if len(apps) < 50 {
		t.Error("only read", len(apps), "apps")
	}
	// A renamed app would lose its logo without anyone noticing.
	scan := ""
	files, _ := filepath.Glob("../internal/scanner/*.go")
	for _, f := range files {
		body, _ := os.ReadFile(f)
		scan += string(body)
	}
	for n := range apps {
		if !strings.Contains(scan, `"`+n+`"`) {
			t.Error("the scan has no app named", n)
		}
	}
}
