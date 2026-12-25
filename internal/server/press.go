package server

import (
	"context"
	"errors"

	"github.com/ispacecase/outtakarr/internal/core"
)

// PressShow is one piece of work as the page shows it.
type PressShow struct {
	core.Shrink
	Was   int64 `json:"was"`
	Is    int64 `json:"is"`
	Made  bool  `json:"made"` // is counts what is there, not what is likely
	Count int   `json:"count"`
}

func (s *Server) pressRoutes() map[string]route {
	id := func(c *call) (string, error) {
		var x struct{ ID string }
		err := c.into(&x)
		return x.ID, err
	}
	show := func(ss []core.Shrink) []PressShow {
		out := []PressShow{}
		for _, x := range ss {
			if x.State == "over" {
				continue
			}
			y := PressShow{Shrink: x, Count: len(x.Files), Made: true}
			for _, f := range x.Files {
				y.Was += f.Alloc
				if f.New != nil {
					y.Is += f.New.Alloc
				} else {
					y.Is, y.Made = y.Is+f.Likely, false
				}
			}
			y.Files, y.Agreed = nil, nil
			out = append(out, y)
		}
		return out
	}
	return map[string]route{
		"GET press": {Operator, func(c *call) (any, error) {
			return map[string]any{"line": s.E.Line(), "stopped": s.E.Settings().Automatic.Stop, "items": show(s.E.Shrinks())}, nil
		}},
		"GET press/studio": {Operator, func(c *call) (any, error) { return s.E.Studio(c.Context()), nil }},
		"POST press/try": {Operator, func(c *call) (any, error) { // makes a few seconds smaller, for real, and changes nothing
			var x struct{ Row, Level string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return s.E.Taste(c.Context(), x.Row, x.Level)
		}},
		"POST preview/press": {Operator, func(c *call) (any, error) {
			var x struct {
				Rows    []string
				Level   string
				Forever bool
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if len(x.Rows) == 0 {
				return nil, bad("choose something first")
			}
			p, err := s.E.PreviewPress(c.Context(), c.Who.Name, core.Choice{Rows: x.Rows, Level: x.Level, How: core.How{Forever: x.Forever}})
			if err != nil {
				return nil, err
			}
			return s.planShow(p), nil
		}},
		"POST press/begin": {Operator, func(c *call) (any, error) {
			var x struct{ Plan string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			ss, err := s.E.BeginPress(context.WithoutCancel(c.Context()), c.Who.Name, x.Plan)
			var ch core.Changed
			if errors.As(err, &ch) {
				return nil, fail{409, err.Error(), s.planShow(ch.Plan)}
			}
			if err != nil {
				return nil, bad("%v", err)
			}
			return show(ss), nil
		}},
		"POST press/pause": {Operator, func(c *call) (any, error) {
			var x struct {
				On    *bool
				Quiet *bool
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			ctx := context.WithoutCancel(c.Context())
			if x.Quiet != nil {
				if err := s.E.Hush(ctx, *x.Quiet); err != nil {
					return nil, err
				}
			}
			if x.On != nil {
				if err := s.E.PauseLine(ctx, *x.On); err != nil {
					return nil, err
				}
			}
			return s.E.Line(), nil
		}},
		"POST press/off": {Operator, func(c *call) (any, error) {
			x, err := id(c)
			if err != nil {
				return nil, err
			}
			if err := s.E.CallOff(context.WithoutCancel(c.Context()), x); err != nil {
				return nil, bad("%v", err)
			}
			return ok, nil
		}},
		"POST preview/shrink": {Operator, func(c *call) (any, error) { // the change itself, when it did not go ahead alone
			x, err := id(c)
			if err != nil {
				return nil, err
			}
			p, err := s.E.PreviewShrink(c.Context(), c.Who.Name, x)
			if err != nil {
				return nil, bad("%v", err)
			}
			return s.planShow(p), nil
		}},
	}
}
