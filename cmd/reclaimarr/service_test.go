package main

import (
	"strings"
	"testing"
)

func TestNamesCannotBecomeCommands(t *testing.T) {
	bad := "/media\n* * * * * touch /tmp/x"
	for _, h := range []*home{{dir: bad}, {dir: "/ok", role: "helper", args: []string{"--allow", bad}}, {dir: "/a\rb"}} {
		if h.oneLine() == nil {
			t.Errorf("accepted %q %q", h.dir, h.args)
		}
	}
	h := &home{dir: `/it's 100% "fine" $(x)`}
	if err := h.oneLine(); err != nil {
		t.Fatal(err)
	}
	if l := h.line(); strings.Contains(l, "\n") || !strings.Contains(l, `'/it'\''s 100\% "fine" $(x)'`) {
		t.Fatal(l)
	}
}
