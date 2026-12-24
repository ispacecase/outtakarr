package core

import (
	"fmt"
	"strings"
)

// Filter is one test, or a group of them. Every test answers yes, no or unknown.
type Filter struct {
	All   []Filter `json:"all,omitempty"`
	Any   []Filter `json:"any,omitempty"`
	Field string   `json:"field,omitempty"`
	Op    string   `json:"op,omitempty"` // is, not, >=, <=, has, unknown, known
	Value any      `json:"value,omitempty"`
}

type Tri int8

const (
	No      Tri = -1
	Unknown Tri = 0
	Yes     Tri = 1
)

func tri(b bool) Tri {
	if b {
		return Yes
	}
	return No
}

func triP(b *bool) Tri {
	if b == nil {
		return Unknown
	}
	return tri(*b)
}

func (t Tri) ptr() *bool {
	if t == Unknown {
		return nil
	}
	b := t == Yes
	return &b
}

func (f *Filter) empty() bool {
	return f == nil || (f.Field == "" && len(f.All) == 0 && len(f.Any) == 0)
}

// Test evaluates the filter. An empty filter says yes.
func (f *Filter) Test(r *Row) Tri {
	if f.empty() {
		return Yes
	}
	if f.Field == "" {
		out := Yes
		for i := range f.All {
			out = min(out, f.All[i].Test(r))
		}
		if len(f.Any) > 0 {
			any := No
			for i := range f.Any {
				any = max(any, f.Any[i].Test(r))
			}
			out = min(out, any)
		}
		return out
	}
	v, known := r.Field(f.Field)
	switch f.Op {
	case "unknown":
		return tri(!known)
	case "known":
		return tri(known)
	}
	if !known {
		return Unknown
	}
	switch x := v.(type) {
	case float64:
		w, ok := toF(f.Value)
		if !ok {
			return Unknown
		}
		switch f.Op {
		case ">=":
			return tri(x >= w)
		case "<=":
			return tri(x <= w)
		case "is":
			return tri(x == w)
		case "not":
			return tri(x != w)
		}
	case bool:
		w, ok := f.Value.(bool)
		if !ok {
			w = fmt.Sprint(f.Value) == "true"
		}
		return tri((x == w) == (f.Op != "not"))
	case string:
		return text(f.Op, []string{x}, fmt.Sprint(f.Value))
	case []string:
		return text(f.Op, x, fmt.Sprint(f.Value))
	}
	return Unknown
}

func text(op string, have []string, want string) Tri {
	want = strings.ToLower(strings.TrimSpace(want))
	hit := false
	for _, h := range have {
		h = strings.ToLower(h)
		if op == "has" && strings.Contains(h, want) || op != "has" && h == want {
			hit = true
		}
	}
	return tri(hit == (op != "not"))
}

func toF(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		var f float64
		_, err := fmt.Sscanf(x, "%g", &f)
		return f, err == nil
	}
	return 0, false
}

// Check reports a field or test that does not exist, so a mistyped filter never silently matches.
func (f *Filter) Check() error {
	if f.empty() {
		return nil
	}
	if f.Field != "" {
		if _, ok := Fields[f.Field]; !ok {
			return fmt.Errorf("there is no field called %q", f.Field)
		}
		switch f.Op {
		case "is", "not", ">=", "<=", "has", "unknown", "known":
			return nil
		}
		return fmt.Errorf("there is no test called %q", f.Op)
	}
	for _, g := range append(append([]Filter{}, f.All...), f.Any...) {
		if err := g.Check(); err != nil {
			return err
		}
	}
	return nil
}
