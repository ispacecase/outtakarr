package server

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// What a visitor reads must lead somewhere, and never into our own working notes.
func TestThePagesForPeople(t *testing.T) {
	top := "../../"
	docs, _ := filepath.Glob(top + "docs/*.md")
	anchor := func(s string) string {
		s = regexp.MustCompile(`[^\w\- ]`).ReplaceAllString(strings.ToLower(s), "")
		return strings.ReplaceAll(s, " ", "-")
	}
	for _, f := range append(docs, top+"README.md", top+"CONTRIBUTING.md") {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`\]\(([^)]+)\)`).FindAllStringSubmatch(string(b), -1) {
			to, part, _ := strings.Cut(m[1], "#")
			if strings.HasPrefix(to, "http") {
				continue
			}
			at := f
			if to != "" {
				at = filepath.Join(filepath.Dir(f), to)
			}
			body, err := os.ReadFile(at)
			if s, e := os.Stat(at); e != nil {
				t.Errorf("%s leads to %s, which is not there", f, m[1])
			} else if s.IsDir() {
				continue
			} else if err != nil {
				t.Error(err)
			}
			if part != "" {
				found := false
				for _, h := range regexp.MustCompile(`(?m)^#+ (.+)$`).FindAllStringSubmatch(string(body), -1) {
					found = found || anchor(h[1]) == part
				}
				if !found {
					t.Errorf("%s: no heading for %s", f, m[1])
				}
			}
		}
		if m := regexp.MustCompile(`notes/|CLAUDE|DECISIONS|STATUS\.md|IDEAS|the-brief|what-it-does`).FindString(string(b)); m != "" {
			t.Errorf("%s mentions %s, which is for us and not for a visitor", f, m)
		}
	}
}

// The logo lives in brand/. The page carries copies, because a program can only take along what is next to it.
func TestTheLogoIsTheRealOne(t *testing.T) {
	for a, b := range map[string]string{"reclaimarr-logo.svg": "logo.svg", "reclaimarr-logo-small.svg": "icon.svg"} {
		x, e1 := os.ReadFile("../../brand/" + a)
		y, e2 := os.ReadFile("../../web/" + b)
		if e1 != nil || e2 != nil || string(x) != string(y) {
			t.Errorf("web/%s is not brand/%s", b, a)
		}
	}
}
