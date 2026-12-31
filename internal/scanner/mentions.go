package scanner

import (
	"bytes"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
)

// finder looks for all model names in a file at once, reading it one time.
type finder struct {
	starts [1 << 16]bool // the first two letters of any name
	names  map[uint16][]needle
}

type needle struct {
	text []byte
	it   *model.Item
}

func newFinder(items []*model.Item) *finder {
	f := &finder{names: map[uint16][]needle{}}
	for _, it := range items {
		for _, n := range it.Needle {
			if len(n) > 1 {
				k := uint16(n[0])<<8 | uint16(n[1])
				f.starts[k] = true
				f.names[k] = append(f.names[k], needle{[]byte(n), it})
			}
		}
	}
	return f
}

func wordByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '-'
}

// in returns the items that a file mentions. Only whole names count, so
// "org/llama" does not match "org/llama-2".
func (f *finder) in(body []byte) map[*model.Item]bool {
	var out map[*model.Item]bool
	var lower []byte
	for i := 0; i+1 < len(body); i++ {
		k := uint16(body[i])<<8 | uint16(body[i+1])
		if !f.starts[k] || i > 0 && wordByte(body[i-1]) {
			continue
		}
		for _, n := range f.names[k] {
			if out[n.it] || !bytes.HasPrefix(body[i:], n.text) {
				continue
			}
			end := i + len(n.text)
			if end < len(body) && (wordByte(body[end]) || body[end] == '.' && end+1 < len(body) && body[end+1] >= '0' && body[end+1] <= '9') {
				continue
			}
			if n.it.Weak { // a short name only counts in a file that also names the tool
				if lower == nil {
					lower = bytes.ToLower(body)
				}
				if !bytes.Contains(lower, []byte(strings.ToLower(n.it.Source))) {
					continue
				}
			}
			if out == nil {
				out = map[*model.Item]bool{}
			}
			out[n.it] = true
		}
	}
	return out
}
