package packages

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
)

// The only places this package connects to. Tests point them somewhere else.
var (
	PyPI     = "https://pypi.org"
	NpmJS    = "https://registry.npmjs.org"
	NpmStats = "https://api.npmjs.org"
	OSV      = "https://api.osv.dev"
)

// Cooldown is how old a version should be. Harmful versions are mostly found
// and taken down within days.
const Cooldown = 7 * 24 * time.Hour

const mostBytes = 128 << 20

var errMissing = errors.New("not found")

var client = &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 4 || r.URL.Host != via[0].URL.Host || r.URL.Scheme != via[0].URL.Scheme {
		return errors.New("the registry pointed to another address")
	}
	return nil
}}

func ask(ctx context.Context, address, accept string, send, out any) error {
	var body io.Reader
	method := "GET"
	if send != nil {
		raw, err := json.Marshal(send)
		if err != nil {
			return err
		}
		method, body = "POST", bytes.NewReader(raw)
	}
	r, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	r.Header.Set("User-Agent", "pc-akinator")
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	if send != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(r)
	if err != nil {
		return fmt.Errorf("%s could not be reached. Check your internet connection", r.URL.Host)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return errMissing
	} else if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered with error %d. Try again later", r.URL.Host, res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, mostBytes)).Decode(out); err != nil {
		return fmt.Errorf("the answer from %s could not be read", r.URL.Host)
	}
	return nil
}

// Release is one published version.
type Release struct {
	Version   string    `json:"version"`
	Time      time.Time `json:"time"`
	Pulled    string    `json:"pulled"` // why its author advises against it
	NoFit     string    `json:"noFit"`  // why it can't be installed here
	Early     bool      `json:"early"`  // alpha, beta and so on
	checksums []string  // sha256 of every file on PyPI
	proof     string    // where PyPI keeps the publisher's proof
}

// Info is what a registry says about a package.
type Info struct {
	Name     string    `json:"name"`
	Summary  string    `json:"summary"`
	Home     string    `json:"home"`
	Releases []Release `json:"releases"` // newest first
	First    time.Time `json:"first"`    // when the first version came out
	latest   string
}

func (i *Info) release(v string) *Release {
	for k := range i.Releases {
		if i.Releases[k].Version == v || compare(i.Releases[k].Version, v) == 0 {
			return &i.Releases[k]
		}
	}
	return nil
}

// Lookup reads everything about one package. python is the version of the
// environment, to leave out what can't be installed there.
func Lookup(ctx context.Context, kind, name, python string) (*Info, error) {
	if !ValidName(kind, name) {
		return nil, errors.New("that is not a package name. Type only the name, without a link, a command or a version")
	}
	var info *Info
	var err error
	if kind == Python {
		info, err = lookupPython(ctx, name, python)
	} else {
		info, err = lookupNpm(ctx, name)
	}
	if errors.Is(err, errMissing) {
		return nil, fmt.Errorf("there is no package called %s on %s", name, siteOf(kind))
	} else if err != nil {
		return nil, err
	}
	sort.SliceStable(info.Releases, func(a, b int) bool { return compare(info.Releases[a].Version, info.Releases[b].Version) > 0 })
	if kind == Python {
		var doc struct {
			Info struct {
				Summary, Home_page string
				Project_urls       map[string]string
			}
		}
		if ask(ctx, PyPI+"/pypi/"+canon(name)+"/json", "", nil, &doc) == nil {
			info.Summary, info.Home = doc.Info.Summary, doc.Info.Home_page
			for _, k := range []string{"Homepage", "homepage", "Repository", "Source", "Source Code"} {
				if info.Home == "" {
					info.Home = doc.Info.Project_urls[k]
				}
			}
		}
	}
	info.Summary = short(info.Summary, 300)
	for _, r := range info.Releases {
		if !r.Time.IsZero() && (info.First.IsZero() || r.Time.Before(info.First)) {
			info.First = r.Time
		}
	}
	return info, nil
}

func siteOf(kind string) string {
	if kind == Python {
		return "PyPI"
	}
	return "npm"
}

func lookupPython(ctx context.Context, name, python string) (*Info, error) {
	var doc struct {
		Name     string
		Versions []string
		Status   struct{ Status, Reason string } `json:"project-status"`
		Files    []struct {
			Filename   string
			Hashes     map[string]string
			Provenance string
			Yanked     any
			Time       time.Time `json:"upload-time"`
			Python     string    `json:"requires-python"`
		}
	}
	if err := ask(ctx, PyPI+"/simple/"+canon(name)+"/", "application/vnd.pypi.simple.v1+json", nil, &doc); err != nil {
		return nil, err
	}
	if doc.Status.Status == "quarantined" {
		return nil, fmt.Errorf("PyPI has locked %s because it may be harmful", name)
	}
	type seen struct {
		*Release
		wheel, fits, kept bool
	}
	got := map[string]*seen{}
	key := func(v string) string { return fmt.Sprint(parse(v)) }
	for _, v := range doc.Versions {
		if ValidVersion(v) {
			got[key(v)] = &seen{Release: &Release{Version: v, Early: unfinished(v)}}
		}
	}
	for _, f := range doc.Files {
		wheel := strings.HasSuffix(f.Filename, ".whl")
		stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(f.Filename, ".whl"), ".tar.gz"), ".zip")
		var ver string
		if parts := strings.Split(stem, "-"); wheel && len(parts) > 1 {
			ver = parts[1]
		} else if len(parts) > 1 {
			ver = parts[len(parts)-1]
		}
		r := got[key(ver)]
		if ver == "" || r == nil {
			continue
		}
		if r.Time.IsZero() || f.Time.Before(r.Time) {
			r.Time = f.Time
		}
		if sum := f.Hashes["sha256"]; sum != "" {
			r.checksums = append(r.checksums, sum)
		}
		if f.Provenance != "" && (wheel || r.proof == "") {
			r.proof = f.Provenance
		}
		r.wheel = r.wheel || wheel
		r.fits = r.fits || allows(f.Python, python)
		switch y := f.Yanked.(type) {
		case string:
			r.Pulled = y
			if y == "" {
				r.Pulled = "no reason given"
			}
		case bool:
			if y {
				r.Pulled = "no reason given"
			} else {
				r.kept = true
			}
		default:
			r.kept = true
		}
	}
	info := &Info{Name: doc.Name}
	for _, r := range got {
		if len(r.checksums) == 0 {
			continue // published without any file
		}
		if r.kept {
			r.Pulled = ""
		}
		if !r.fits {
			r.NoFit = "needs another Python version"
		} else if !r.wheel {
			r.NoFit = "only source code, which would run while installing"
		}
		info.Releases = append(info.Releases, *r.Release)
	}
	if len(info.Releases) == 0 {
		return nil, errMissing
	}
	return info, nil
}

func lookupNpm(ctx context.Context, name string) (*Info, error) {
	var doc struct {
		Name, Description string
		Homepage          any
		Tags              map[string]string `json:"dist-tags"`
		Time              map[string]any
		Versions          map[string]struct{ Deprecated any }
	}
	if err := ask(ctx, NpmJS+"/"+strings.Replace(name, "/", "%2f", 1), "", nil, &doc); err != nil {
		return nil, err
	}
	if len(doc.Versions) == 0 {
		return nil, errMissing
	}
	info := &Info{Name: doc.Name, Summary: doc.Description, latest: doc.Tags["latest"]}
	info.Home, _ = doc.Homepage.(string)
	for v, d := range doc.Versions {
		if !ValidVersion(v) {
			continue
		}
		r := Release{Version: v, Early: unfinished(v)}
		if s, _ := doc.Time[v].(string); s != "" {
			r.Time, _ = time.Parse(time.RFC3339, s)
		}
		if s, _ := d.Deprecated.(string); s != "" {
			r.Pulled = s
		}
		info.Releases = append(info.Releases, r)
	}
	return info, nil
}

// Best is the version to suggest: the newest finished one that fits and has
// been out for a week. When all are newer than that, it is the newest.
func (i *Info) Best() *Release {
	var fresh *Release
	for k := range i.Releases {
		r := &i.Releases[k]
		if r.Early || r.Pulled != "" || r.NoFit != "" || i.latest != "" && compare(r.Version, i.latest) > 0 {
			continue
		}
		if time.Since(r.Time) >= Cooldown {
			return r
		}
		if fresh == nil {
			fresh = r
		}
	}
	return fresh
}

type Problem = model.Problem

// listed asks OSV which exact versions have a known problem, and returns the
// numbers of the reports. OSV collects the OpenSSF list of harmful packages too.
func listed(ctx context.Context, kind string, l []Want) (map[Want][]string, error) {
	type pack struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	}
	type query struct {
		Package pack   `json:"package"`
		Version string `json:"version"`
		Page    string `json:"page_token,omitempty"`
		want    Want
	}
	var ask1 []query
	for _, w := range l {
		if kind == Python {
			ask1 = append(ask1, query{Package: pack{canon(w.Name), "PyPI"}, Version: w.Version, want: w})
		} else {
			ask1 = append(ask1, query{Package: pack{w.Name, "npm"}, Version: w.Version, want: w})
		}
	}
	out := map[Want][]string{}
	for round := 0; len(ask1) > 0; round++ {
		if round > 20 {
			return nil, errors.New("the answer from the malware list did not end")
		}
		var next []query
		for part := range slices.Chunk(ask1, 500) {
			var got struct {
				Results []struct {
					Vulns []struct{ ID string }
					Next  string `json:"next_page_token"`
				}
			}
			if err := ask(ctx, OSV+"/v1/querybatch", "", map[string]any{"queries": part}, &got); err != nil {
				return nil, err
			}
			if len(got.Results) != len(part) {
				return nil, errors.New("the answer from the malware list could not be read")
			}
			for i, r := range got.Results {
				for _, v := range r.Vulns {
					out[part[i].want] = append(out[part[i].want], v.ID)
				}
				if r.Next != "" { // more reports than fit in one answer
					q := part[i]
					q.Page = r.Next
					next = append(next, q)
				}
			}
		}
		ask1 = next
	}
	return out, nil
}

func isMalware(id string) bool { return strings.HasPrefix(id, "MAL-") }

func harmful(id string) Problem {
	return Problem{ID: id, Title: "On the public list of harmful packages", Level: "critical", Malware: true}
}

// malware returns only the versions that are on the list of harmful packages.
func malware(ctx context.Context, kind string, l []Want) (map[Want][]Problem, error) {
	ids, err := listed(ctx, kind, l)
	if err != nil {
		return nil, err
	}
	out := map[Want][]Problem{}
	for w, x := range ids {
		for _, id := range x {
			if isMalware(id) {
				out[w] = append(out[w], harmful(id))
			}
		}
	}
	return out, nil
}

// problems lists the known security problems of exact versions, and malware.
func problems(ctx context.Context, kind string, l []Want) (map[Want][]Problem, error) {
	ids, err := listed(ctx, kind, l)
	if err != nil {
		return nil, err
	}
	out := map[Want][]Problem{}
	var known []Want // those with a report to read
	for _, w := range l {
		plain := false
		for _, id := range ids[w] {
			if isMalware(id) {
				out[w] = append(out[w], harmful(id))
			} else {
				plain = true
			}
		}
		if plain {
			known = append(known, w)
		}
	}
	if kind == Npm {
		// The answer is per name, so two versions of one package go in two rounds.
		for rest := l; len(rest) > 0; {
			names, now, later := map[string][]string{}, []Want{}, []Want{}
			for _, w := range rest {
				if names[w.Name] != nil || len(now) >= 1000 {
					later = append(later, w)
				} else {
					names[w.Name], now = []string{w.Version}, append(now, w)
				}
			}
			if err := npmProblems(ctx, names, now, out); err != nil {
				return nil, err
			}
			rest = later
		}
		return out, nil
	}
	var mu sync.Mutex
	err = each(known, func(w Want) error {
		var doc struct {
			Vulnerabilities []struct {
				ID, Details string
				Aliases     []string
				Summary     *string
				Fixed       []string `json:"fixed_in"`
				Withdrawn   *string
			}
		}
		if err := ask(ctx, PyPI+"/pypi/"+canon(w.Name)+"/"+url.PathEscape(w.Version)+"/json", "", nil, &doc); err != nil && !errors.Is(err, errMissing) {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		explained := map[string]bool{}
		for _, v := range doc.Vulnerabilities {
			for _, id := range append(v.Aliases, v.ID) {
				explained[id] = true
			}
			if v.Withdrawn != nil {
				continue
			}
			p := Problem{ID: v.ID, Title: v.Details, Malware: isMalware(v.ID)}
			for _, a := range v.Aliases {
				if strings.HasPrefix(a, "CVE-") {
					p.ID = a
				}
			}
			if v.Summary != nil && *v.Summary != "" {
				p.Title = *v.Summary
			}
			p.Title = short(p.Title, 160)
			for _, f := range v.Fixed { // the smallest fix above the installed version
				if compare(f, w.Version) > 0 && (p.Fixed == "" || compare(f, p.Fixed) < 0) {
					p.Fixed = f
				}
			}
			if !slices.ContainsFunc(out[w], func(o Problem) bool { return o.ID == p.ID }) {
				out[w] = append(out[w], p)
			}
		}
		for _, id := range ids[w] { // PyPI doesn't have the text of this one
			if !isMalware(id) && !explained[id] {
				out[w] = append(out[w], Problem{ID: id, Title: "On the security list OSV"})
			}
		}
		return nil
	})
	return out, err
}

// fixedIn finds the first version after v that npm's rule no longer covers, in
// rules such as ">=4.0.0 <4.17.21 || <3.1.0".
func fixedIn(rule, v string) string {
	best := ""
	for _, m := range upTo.FindAllStringSubmatch(rule, -1) {
		if compare(m[1], v) > 0 && (best == "" || compare(m[1], best) < 0) {
			best = m[1]
		}
	}
	return best
}

var upTo = regexp.MustCompile(`<\s*([0-9][0-9A-Za-z.+-]*)`)

func npmProblems(ctx context.Context, names map[string][]string, l []Want, out map[Want][]Problem) error {
	var got map[string][]struct {
		URL, Title, Severity string
		Rule                 string `json:"vulnerable_versions"`
		CWE                  []string
	}
	if err := ask(ctx, NpmJS+"/-/npm/v1/security/advisories/bulk", "", names, &got); err != nil {
		return err
	}
	for _, w := range l {
		for _, a := range got[w.Name] {
			out[w] = append(out[w], Problem{ID: a.URL[strings.LastIndex(a.URL, "/")+1:], Title: short(a.Title, 160), Level: a.Severity, Fixed: fixedIn(a.Rule, w.Version), Malware: slices.Contains(a.CWE, "CWE-506")})
		}
	}
	return nil
}

func short(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

// each runs a few at a time and returns the first error.
func each[T any](l []T, fn func(T) error) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	slots := make(chan struct{}, 8)
	for _, x := range l {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			if err := fn(x); err != nil {
				mu.Lock()
				if first == nil {
					first = err
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return first
}

// publisher names the public code and build that a version came from, when the
// registry holds a proof of it.
func publisher(ctx context.Context, kind, name string, r *Release) string {
	repo := ""
	if kind == Python {
		if r == nil || !strings.HasPrefix(r.proof, PyPI+"/") {
			return ""
		}
		var doc struct {
			Bundles []struct {
				Publisher struct{ Kind, Repository string }
			} `json:"attestation_bundles"`
		}
		if ask(ctx, r.proof, "", nil, &doc) == nil && len(doc.Bundles) > 0 {
			p := doc.Bundles[0].Publisher
			repo = map[string]string{"GitHub": "github.com/", "GitLab": "gitlab.com/"}[p.Kind] + p.Repository
		}
	} else if r != nil {
		var doc struct {
			Attestations []struct {
				Bundle struct{ DsseEnvelope struct{ Payload string } }
			}
		}
		if ask(ctx, NpmJS+"/-/npm/v1/attestations/"+strings.Replace(name, "/", "%2f", 1)+"@"+url.PathEscape(r.Version), "", nil, &doc) != nil {
			return ""
		}
		for _, a := range doc.Attestations {
			var st struct {
				Predicate struct {
					BuildDefinition struct {
						ExternalParameters struct{ Workflow struct{ Repository string } }
					}
				}
			}
			raw, _ := base64.StdEncoding.DecodeString(a.Bundle.DsseEnvelope.Payload)
			json.Unmarshal(raw, &st)
			if s := st.Predicate.BuildDefinition.ExternalParameters.Workflow.Repository; s != "" {
				repo = strings.TrimPrefix(s, "https://")
			}
		}
	}
	return short(repo, 120)
}

// downloads is how often npm served a package last week, or -1.
func downloads(ctx context.Context, name string) int {
	var doc struct{ Downloads *int }
	if ask(ctx, NpmStats+"/downloads/point/last-week/"+name, "", nil, &doc) != nil || doc.Downloads == nil {
		return -1
	}
	return *doc.Downloads
}

// Status is what a check for updates found for one installed package.
type Status struct {
	Name     string    `json:"name"`
	Best     string    `json:"best"` // empty when it is up to date
	Small    bool      `json:"small"`
	Problems []Problem `json:"problems"`
	Unknown  bool      `json:"unknown"` // the registry doesn't have it
}

// Check looks for updates and known problems. It sends the names and versions
// of the installed packages to the registry and to OSV.
func Check(ctx context.Context, e *Env) ([]Status, error) {
	l := []Want{}
	for _, p := range e.Packages {
		if ValidName(e.Kind, p.Name) && ValidVersion(p.Version) {
			l = append(l, Want{p.Name, p.Version})
		}
	}
	if len(l) == 0 {
		return []Status{}, nil
	}
	bad, err := problems(ctx, e.Kind, l)
	if err != nil {
		return nil, err
	}
	out := make([]Status, len(l))
	at := make([]int, len(l))
	for i := range at {
		at[i] = i
	}
	err = each(at, func(i int) error {
		w := l[i]
		st := Status{Name: w.Name, Problems: bad[w]}
		if st.Problems == nil {
			st.Problems = []Problem{}
		}
		best := ""
		if e.Kind == Python {
			info, err := lookupPython(ctx, w.Name, e.Runtime)
			if errors.Is(err, errMissing) {
				st.Unknown = true
			} else if err != nil {
				return err
			} else if r := infoBest(info); r != nil {
				best = r.Version
			}
		} else if e.find(w.Name).Direct { // the others are updated together with what needs them
			var doc struct{ Version string }
			if err := ask(ctx, NpmJS+"/"+strings.Replace(w.Name, "/", "%2f", 1)+"/latest", "", nil, &doc); errors.Is(err, errMissing) {
				st.Unknown = true
			} else if err != nil {
				return err
			}
			best = doc.Version
		}
		if best != "" && ValidVersion(best) && compare(best, w.Version) > 0 {
			st.Best, st.Small = best, small(w.Version, best)
		}
		out[i] = st
		return nil
	})
	return out, err
}

func infoBest(i *Info) *Release {
	sort.SliceStable(i.Releases, func(a, b int) bool { return compare(i.Releases[a].Version, i.Releases[b].Version) > 0 })
	return i.Best()
}
