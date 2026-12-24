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
