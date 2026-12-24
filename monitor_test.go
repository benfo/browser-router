package main

import (
	"reflect"
	"testing"
)

func TestSuggestPatterns(t *testing.T) {
	got := suggestPatterns(mustParse(t, "https://Docs.GitHub.com:8443/myorg/repo"))
	want := []string{"docs.github.com:8443", "docs.github.com", "*.github.com", "docs.github.com/myorg"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := suggestPatterns(mustParse(t, "file:///C:/page.html")); len(got) != 0 {
		t.Errorf("suggestions for a URL without a host: %q", got)
	}
}

// Every suggestion must be a valid rule that matches the URL it came from.
func TestSuggestedPatternsMatch(t *testing.T) {
	for _, raw := range []string{
		"https://github.com/myorg/repo",
		"https://a.b.Example.com/x?y=1#z",
		"http://localhost:3000/api/v1",
		"http://192.168.1.10:8080/admin",
		"http://[::1]:3000/x",
		"https://example.com/a%20b/c",
		"https://example.com/a%3Fb/c",
		"https://example.com",
	} {
		u := mustParse(t, raw)
		for _, p := range suggestPatterns(u) {
			if err := validatePattern(p); err != nil {
				t.Errorf("%s: suggestion %q is invalid: %v", raw, p, err)
			}
			if !matchRule(p, u) {
				t.Errorf("%s: suggestion %q does not match", raw, p)
			}
		}
	}
}
