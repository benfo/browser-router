//go:build !handler

package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func patternsOf(stops []linkStop) []string {
	var out []string
	for _, s := range stops {
		out = append(out, s.pattern)
	}
	return out
}

func TestLinkStops(t *testing.T) {
	tests := []struct {
		link  string
		want  []string
		start string
	}{
		{"https://docs.google.com/document/d", []string{"*.google.com", "docs.google.com", "docs.google.com/document", "docs.google.com/document/d"}, "docs.google.com"},
		{"https://GitHub.com/myorg/", []string{"*.github.com", "github.com", "github.com/myorg"}, "github.com"},
		{"https://www.example.com", []string{"*.example.com", "www.example.com"}, "*.example.com"},
		{"https://a.b.example.com", []string{"*.example.com", "*.b.example.com", "a.b.example.com"}, "a.b.example.com"},
		{"https://shop.example.co.uk", []string{"*.example.co.uk", "shop.example.co.uk"}, "shop.example.co.uk"},
		{"https://me.github.io/blog", []string{"*.me.github.io", "me.github.io", "me.github.io/blog"}, "me.github.io"},
		{"http://localhost:3000/api", []string{"localhost", "localhost:3000", "localhost:3000/api"}, "localhost:3000"},
		{"http://192.168.1.10/admin", []string{"192.168.1.10", "192.168.1.10/admin"}, "192.168.1.10"},
		{"https://example.com:8443/x", []string{"*.example.com", "example.com", "example.com:8443", "example.com:8443/x"}, "example.com"},
		{"https://example.com/a//b", []string{"*.example.com", "example.com", "example.com/a"}, "example.com"},
	}
	for _, tt := range tests {
		stops, start := linkStops(mustParse(t, tt.link))
		if got := patternsOf(stops); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.link, got, tt.want)
		} else if got[start] != tt.start {
			t.Errorf("%s: starts on %q, want %q", tt.link, got[start], tt.start)
		}
	}
}

// Every stop must be a valid rule for its link, and narrower than the one before.
func TestLinkStopsAreNested(t *testing.T) {
	for _, link := range []string{
		"https://user:secret@a.b.Example.com:8443/x/y?z=1#f",
		"https://www.bbc.co.uk/news/uk",
		"http://localhost:3000/api/v1",
		"http://app.localhost:3000/x",
		"http://[::1]:3000/x/y",
		"http://[::1]/x",
		"https://example.com/a%20b/c",
		"https://example.com/a%3Fb/c",
		"https://github.io/x",
		"https://jira.corp/browse/X-1",
	} {
		u := mustParse(t, link)
		stops, start := linkStops(u)
		if len(stops) == 0 || start < 0 || start >= len(stops) {
			t.Fatalf("%s: stops %v, start %d", link, stops, start)
		}
		text := linkText(u)
		if strings.Contains(text, "secret") {
			t.Errorf("password shown: %s", text)
		}
		for i, s := range stops {
			if err := validatePattern(s.pattern); err != nil {
				t.Errorf("%s: %v", link, err)
			}
			if !matchRule(s.pattern, u) {
				t.Errorf("%s: %q does not match its own link", link, s.pattern)
			}
			if i > 0 && (!covers(stops[i-1].pattern, s.pattern) || covers(s.pattern, stops[i-1].pattern)) {
				t.Errorf("%s: %q is not narrower than %q", link, s.pattern, stops[i-1].pattern)
			}
			// The underlined text is the pattern itself, apart from the wildcard.
			under := strings.ToLower(ansi.Cut(text, s.from, s.to))
			if want := strings.ToLower(strings.TrimPrefix(s.pattern, "*.")); strings.Trim(under, "[]") != strings.Trim(want, "[]") {
				t.Errorf("%s: %q underlines %q", link, s.pattern, under)
			}
		}
	}
}

func TestPatternStops(t *testing.T) {
	tests := []struct {
		pattern string
		want    []string
	}{
		{"github.com/myorg", []string{"*.github.com", "github.com", "github.com/myorg"}},
		{"*.google.com", []string{"*.google.com", "google.com"}},
		{"*.docs.google.com", []string{"*.google.com", "*.docs.google.com", "docs.google.com"}},
		{"*.example.com/docs", []string{"*.example.com", "*.example.com/docs", "example.com/docs"}},
		{"*.github.io", []string{"*.github.io", "github.io"}},
		{"localhost:3000", []string{"localhost", "localhost:3000"}},
		{"GitHub.com/Org/", []string{"*.github.com", "github.com", "GitHub.com/Org/"}},
		{"regex:x", nil},
		{"exam*ple.com", nil},
	}
	for _, tt := range tests {
		_, stops, start := patternStops(tt.pattern)
		got := patternsOf(stops)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.pattern, got, tt.want)
		} else if len(got) > 0 && got[start] != tt.pattern {
			t.Errorf("%s: starts on %q", tt.pattern, got[start])
		}
	}
}

func TestCovers(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"github.com", "github.com/myorg", true},
		{"github.com/myorg", "github.com", false},
		{"github.com/myorg", "github.com/myorg2", false},
		{"GitHub.com/", "github.com", true},
		{"*.google.com", "docs.google.com", true},
		{"*.google.com", "google.com", true},
		{"google.com", "*.google.com", false},
		{"*.google.com", "*.docs.google.com", true},
		{"*.google.com", "notgoogle.com", false},
		{"localhost", "localhost:3000", true},
		{"localhost:3000", "localhost", false},
		{"[::1]:3000", "[::1]:3000/x", true},
		{"regex:a", "regex:a", true},
		{"regex:.*", "a.com", false},
	}
	for _, tt := range tests {
		if got := covers(tt.a, tt.b); got != tt.want {
			t.Errorf("covers(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestPlaceRule(t *testing.T) {
	rules := []Rule{{Match: "github.com/myorg"}, {Match: "github.com"}, {Match: `regex:^https://jira\.`}, {Match: "*.example.com"}}
	tests := []struct {
		pattern string
		links   []string
		want    int
	}{
		{"github.com/other", nil, 1},                                    // above the site, below its sibling
		{"github.com/myorg/repo", nil, 0},                               // above the rule it narrows
		{"*.github.com", nil, 4},                                        // broad, so below everything
		{"docs.example.com", nil, 3},                                    //
		{"jira.corp", []string{"https://jira.corp/browse/1"}, 2},        // the regex catches the link
		{"jira.corp", nil, 4},                                           // nothing shows that it would
		{`regex:github\.com/x`, []string{"https://github.com/x"}, 1},    // checked with the link
		{`regex:github\.com/x`, []string{"https://unrelated.com/x"}, 0}, // can't tell, so first
	}
	for _, tt := range tests {
		if got := placeRule(rules, tt.pattern, tt.links); got != tt.want {
			t.Errorf("%s with %v goes to %d, want %d", tt.pattern, tt.links, got, tt.want)
		}
	}
}

// Whatever is added, a plain rule must be able to run and must not disable a
// rule that could run before.
func TestPlacedRulesAlwaysRun(t *testing.T) {
	patterns := []string{"*.a.com", "a.com", "x.a.com", "a.com/p", "a.com/p/q", "x.a.com/p", "a.com:81", "a.com:81/p", "*.x.a.com", "*.a.com/p"}
	cfg := &Config{Browsers: map[string]BrowserDef{"b": {}}}
	for step := 1; step < len(patterns); step++ {
		cfg.Rules = nil
		for i := range patterns {
			pattern := patterns[(i*step+step)%len(patterns)]
			plan, err := planRule(cfg, Rule{Match: pattern, Browser: "b"}, -1, nil)
			if err != nil {
				t.Fatal(err)
			}
			cfg = plan.cfg
			for j := range cfg.Rules {
				if by := blockedBy(cfg.Rules, j); by >= 0 {
					t.Fatalf("after adding %s: %s is blocked by %s", pattern, cfg.Rules[j].Match, cfg.Rules[by].Match)
				}
			}
		}
	}
}

func TestExampleLinksCoverBothSides(t *testing.T) {
	for _, pattern := range []string{"example.com", "*.example.com", "example.com/a", "example.com/a/b", "localhost:3000", "localhost:4000/x", "[::1]:3000", "192.168.1.1"} {
		var in, out int
		for _, link := range exampleLinks(pattern) {
			if matchRule(pattern, mustParse(t, link)) {
				in++
			} else {
				out++
			}
		}
		if in == 0 || out == 0 {
			t.Errorf("%s: %d matching and %d other examples", pattern, in, out)
		}
	}
}
