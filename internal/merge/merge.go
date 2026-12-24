// Package merge brings two versions of one thing back together, knowing what both looked like when they last agreed.
// What only one side changed is taken from that side. What both changed is kept from both wherever that is possible.
package merge

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

// words are fields somebody typed. Two versions of those are both kept, one after the other.
var words = map[string]bool{"line": true, "note": true, "text": true, "end": true, "said": true}

type none struct{} // is not there

// Docs merges two JSON documents. Any of the three may be nil: not there. mine is true when this side changed it last.
// Something thrown away on one side and changed on the other stays.
func Docs(base, here, there []byte, mine bool) ([]byte, error) {
	var v [3]any
	for i, b := range [][]byte{base, here, there} {
		v[i] = none{}
		if b == nil {
			continue
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		v[i] = nil
		if err := d.Decode(&v[i]); err != nil {
			return nil, err
		}
	}
	m := merge(v[0], v[1], v[2], mine, "")
	if m == any(none{}) {
		return nil, nil
	}
	return json.Marshal(m)
}

func same(a, b any) bool { return reflect.DeepEqual(a, b) }

func merge(base, a, b any, mine bool, field string) any {
	switch {
	case same(a, b), same(b, base):
		return a
	case same(a, base):
		return b
	case a == any(none{}):
		return b
	case b == any(none{}):
		return a
	}
	if x, ok := a.(map[string]any); ok {
		if y, ok := b.(map[string]any); ok {
			z, _ := base.(map[string]any)
			return maps(z, x, y, mine)
		}
	}
	if x, ok := a.([]any); ok {
		if y, ok := b.([]any); ok {
			z, _ := base.([]any)
			return lists(z, x, y, mine)
		}
	}
	if x, ok := a.(string); ok && words[field] {
		if y, ok := b.(string); ok {
			switch {
			case strings.Contains(x, y):
				return x
			case strings.Contains(y, x):
				return y
			case x < y: // the same on both sides, whoever asks
				return x + "\n" + y
			}
			return y + "\n" + x
		}
	}
	if mine {
		return a
	}
	return b
}

func at(m map[string]any, k string) any {
	if v, ok := m[k]; ok {
		return v
	}
	return none{}
}

func maps(base, a, b map[string]any, mine bool) any {
	out := map[string]any{}
	for _, m := range []map[string]any{a, b} {
		for k := range m {
			if _, done := out[k]; done {
				continue
			}
			if v := merge(at(base, k), at(a, k), at(b, k), mine, k); v != any(none{}) {
				out[k] = v
			}
		}
	}
	return out
}

// name tells the things in a list apart.
func name(v any) string {
	if m, ok := v.(map[string]any); ok {
		for _, k := range []string{"id", "work", "name"} {
			if s, _ := m[k].(string); s != "" {
				return k + "\x00" + s
			}
		}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// lists keeps what is on either list, except what one side took off. The order is that of the side that changed last,
// and what is new from the other stands where it stood there: after what it came after.
func lists(base, a, b []any, mine bool) any {
	if !mine {
		a, b = b, a
	}
	by := func(xs []any) (map[string]any, []string) {
		m, ks := map[string]any{}, []string{}
		for _, x := range xs {
			k := name(x)
			for n := k; ; n += "\x01" { // twice the same is two
				if _, had := m[n]; !had {
					k = n
					break
				}
			}
			m[k] = x
			ks = append(ks, k)
		}
		return m, ks
	}
	z, _ := by(base)
	x, xs := by(a)
	y, ys := by(b)
	order := append([]string{}, xs...)
	for i, k := range ys {
		if _, had := x[k]; had {
			continue
		}
		to := 0
		if i > 0 {
			for j, o := range order {
				if o == ys[i-1] {
					to = j + 1
				}
			}
			for to < len(order) { // what this side added there itself comes first
				if _, old := y[order[to]]; old {
					break
				}
				to++
			}
		}
		order = append(order[:to], append([]string{k}, order[to:]...)...)
	}
	out := []any{}
	for _, k := range order {
		if v := merge(at(z, k), at(x, k), at(y, k), true, ""); v != any(none{}) {
			out = append(out, v)
		}
	}
	return out
}
