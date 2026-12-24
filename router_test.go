package main

import (
	"net/url"
	"testing"
)

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestMatchRule(t *testing.T) {
	tests := []struct {
		pattern, url string
		want         bool
	}{
		{"example.com", "https://example.com/a", true},
		{"example.com", "https://example.com:8443/a", true},
		{"example.com", "https://Example.COM/", true},
		{"Example.com", "https://example.com/", true},
		{"example.com", "https://www.example.com/", false},
		{"example.com", "https://notexample.com/", false},

		{"*.example.com", "https://example.com/", true},
		{"*.example.com", "https://a.b.Example.com/", true},
		{"*.example.com", "https://notexample.com/", false},
		{"*.example.com:8080", "http://a.example.com:8080/", true},
		{"*.example.com:8080", "http://a.example.com/", false},

		{"localhost:3000", "http://localhost:3000/x", true},
		{"localhost:3000", "http://localhost:4000/x", false},
		{"[::1]:3000", "http://[::1]:3000/", true},

		{"github.com/myorg", "https://github.com/myorg", true},
		{"github.com/myorg", "https://GitHub.com/myorg/repo?x=1", true},
		{"github.com/myorg/", "https://github.com/myorg", true},
		{"github.com/myorg", "https://github.com/myorg2", false},
		{"github.com/myorg", "https://github.com/MyOrg", false},
		{"github.com/myorg/repo", "https://github.com/myorg/repo/pulls", true},
		{"github.com/myorg/repo", "https://github.com/myorg/other", false},
		{"github.com/", "https://github.com/anything", true},
		{"*.example.com/docs", "https://a.example.com/docs/1", true},
		{"localhost:3000/api", "http://localhost:3000/api/x", true},

		{`regex:github\.com/myorg`, "https://GitHub.com/myorg/repo", true},
		{`regex:github\.com/myorg`, "https://github.com/other", false},
		{"regex:[bad", "https://example.com/", false},

		{"", `C:\page.html`, false},
	}
	for _, tt := range tests {
		if got := matchRule(tt.pattern, mustParse(t, tt.url)); got != tt.want {
			t.Errorf("matchRule(%q, %q) = %v, want %v", tt.pattern, tt.url, got, tt.want)
		}
	}
}

func TestRouteFirstMatchWins(t *testing.T) {
	cfg := &Config{
		Default: BrowserTarget{Browser: "edge"},
		Rules: []Rule{
			{Match: "github.com/myorg", Browser: "firefox", Profile: "dev"},
			{Match: "github.com", Browser: "chrome"},
		},
	}
	tests := []struct {
		url    string
		target BrowserTarget
		rule   string
	}{
		{"https://github.com/myorg/x", BrowserTarget{"firefox", "dev"}, "github.com/myorg"},
		{"https://github.com/other", BrowserTarget{"chrome", ""}, "github.com"},
		{"https://example.com", BrowserTarget{"edge", ""}, ""},
		{"http://[bad", BrowserTarget{"edge", ""}, ""},
	}
	for _, tt := range tests {
		target, rule := route(tt.url, cfg)
		if target != tt.target || rule != tt.rule {
			t.Errorf("route(%q) = %v, %q; want %v, %q", tt.url, target, rule, tt.target, tt.rule)
		}
	}
}

func TestValidateRule(t *testing.T) {
	cfg := defaultConfig()
	valid := []string{"example.com", "*.example.com", "localhost:3000", "[::1]:3000", "github.com/myorg", `regex:^https://.*\.dev/`}
	for _, p := range valid {
		if err := validateRule(Rule{Match: p, Browser: "chrome"}, cfg); err != nil {
			t.Errorf("%q rejected: %v", p, err)
		}
	}
	invalid := []string{"", "*", "*.", "/path", "regex:", "regex:[bad", "https://example.com", "exam*ple.com", "example.com/*", "example.com/?q=1", "my host"}
	for _, p := range invalid {
		if err := validateRule(Rule{Match: p, Browser: "chrome"}, cfg); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
	if err := validateRule(Rule{Match: "example.com", Browser: "nosuchbrowser"}, cfg); err == nil {
		t.Error("unknown browser accepted")
	}
}
