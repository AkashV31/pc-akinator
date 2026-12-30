package packages

import (
	"regexp"
	"strconv"
	"strings"
)

// version is enough of Python's and npm's version rules to sort by.
type version struct {
	epoch int
	nums  []int
	pre   string // empty for a finished release
	preN  []int
	post  int
}

var pythonVersion = regexp.MustCompile(`^(?:(\d+)!)?v?(\d+(?:\.\d+)*)[-_.]?(?:(a|b|c|rc|alpha|beta|pre|preview)[-_.]?(\d*))?(?:[-_.]?(post|rev|r)[-_.]?(\d*))?(?:[-_.]?dev[-_.]?(\d*))?(?:\+.*)?$`)
var digits = regexp.MustCompile(`\d+`)

func parse(s string) version {
	s = strings.ToLower(strings.TrimSpace(s))
	var v version
	num := func(x string) int { n, _ := strconv.Atoi(x); return n }
	if m := pythonVersion.FindStringSubmatch(s); m != nil && !strings.Contains(strings.SplitN(s, "+", 2)[0], "-") {
		v.epoch = num(m[1])
		for _, p := range strings.Split(m[2], ".") {
			v.nums = append(v.nums, num(p))
		}
		if m[3] != "" {
			v.pre, v.preN = map[string]string{"a": "a", "alpha": "a", "b": "b", "beta": "b"}[m[3]], []int{num(m[4])}
			if v.pre == "" {
				v.pre = "rc"
			}
		}
		if m[5] != "" {
			v.post = num(m[6]) + 1
		}
		if strings.Contains(s, "dev") {
			if v.pre == "" {
				v.pre = "A" // before a, b and rc
			}
			v.preN = append(v.preN, num(m[7])-1<<30)
		}
		return v
	}
	s, _, _ = strings.Cut(s, "+")
	main, pre, _ := strings.Cut(s, "-")
	for _, p := range strings.Split(main, ".") {
		v.nums = append(v.nums, num(p))
	}
	if pre != "" {
		v.pre = strings.TrimRight(digits.ReplaceAllString(pre, ""), ".")
		if v.pre == "" {
			v.pre = "0"
		}
		for _, d := range digits.FindAllString(pre, -1) {
			v.preN = append(v.preN, num(d))
		}
	}
	return v
}

func nth(l []int, i int) int {
	if i < len(l) {
		return l[i]
	}
	return 0
}

// compare is below 0 when a is older than b.
func compare(a, b string) int {
	x, y := parse(a), parse(b)
	if x.epoch != y.epoch {
		return x.epoch - y.epoch
	}
	for i := 0; i < max(len(x.nums), len(y.nums)); i++ {
		if d := nth(x.nums, i) - nth(y.nums, i); d != 0 {
			return d
		}
	}
	if x.pre != y.pre {
		if x.pre == "" {
			return 1
		} else if y.pre == "" {
			return -1
		}
		return strings.Compare(x.pre, y.pre)
	}
	for i := 0; i < max(len(x.preN), len(y.preN)); i++ {
		if d := nth(x.preN, i) - nth(y.preN, i); d != 0 {
			return d
		}
	}
	return x.post - y.post
}

func unfinished(v string) bool { return parse(v).pre != "" }

// small reports whether an update should not break code: the first number stays
// the same, or the second too while the first is still 0.
func small(from, to string) bool {
	a, b := parse(from), parse(to)
	if a.epoch != b.epoch || nth(a.nums, 0) != nth(b.nums, 0) {
		return false
	}
	return nth(a.nums, 0) > 0 || nth(a.nums, 1) == nth(b.nums, 1)
}

// allows reads the part of "requires-python" rules that packages really use.
func allows(rule, python string) bool {
	if python == "" {
		return true
	}
	for _, r := range strings.Split(rule, ",") {
		r = strings.TrimSpace(r)
		op := strings.TrimRight(r[:len(r)-len(strings.TrimLeft(r, "<>=!~"))], " ")
		v := strings.TrimSpace(r[len(op):])
		if v == "" {
			continue
		}
		star := strings.HasSuffix(v, ".*")
		v = strings.TrimSuffix(v, ".*")
		begins := func() bool {
			a, b := parse(python), parse(v)
			for i := range b.nums {
				if nth(a.nums, i) != b.nums[i] {
					return false
				}
			}
			return true
		}
		c, ok := compare(python, v), true
		switch op {
		case ">=":
			ok = c >= 0
		case ">":
			ok = c > 0
		case "<":
			ok = c < 0
		case "<=":
			ok = c <= 0 || star && begins()
		case "==":
			ok = c == 0 || star && begins()
		case "!=":
			ok = c != 0 && !(star && begins())
		}
		if !ok {
			return false
		}
	}
	return true
}
