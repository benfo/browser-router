package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// route returns the target browser and the rule pattern that matched.
// Rule is empty string when the default browser is used.
func route(rawURL string, cfg *Config) (BrowserTarget, string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return cfg.Default, ""
	}

	for _, rule := range cfg.Rules {
		if matchRule(rule.Match, u) {
			return BrowserTarget{Browser: rule.Browser, Profile: rule.Profile}, rule.Match
		}
	}

	return cfg.Default, ""
}

// matchRule supports these pattern types:
//
//	regex:<pattern>   — match full URL with a regular expression
//	host:port         — exact host+port match  (e.g. "localhost:3000")
//	*.example.com     — the domain and any subdomain
//	example.com       — exact hostname match
//	example.com/path  — any of the host forms, limited to a path and everything below it
//
// Hosts are compared case-insensitively, paths case-sensitively.
func matchRule(pattern string, u *url.URL) bool {
	if expr, ok := strings.CutPrefix(pattern, "regex:"); ok {
		re, err := regexp.Compile(expr)
		if err != nil {
			return false
		}
		lower := *u
		lower.Host = strings.ToLower(u.Host)
		return re.MatchString(u.String()) || re.MatchString(lower.String())
	}

	host, path, _ := strings.Cut(pattern, "/")
	return matchHost(strings.ToLower(host), u) && matchPath(path, u.Path)
}

func matchHost(pattern string, u *url.URL) bool {
	if pattern == "" {
		return false
	}
	// Try with and without the port, so a pattern only pins the port if it names one.
	for _, host := range []string{strings.ToLower(u.Host), strings.ToLower(u.Hostname())} {
		if host == pattern {
			return true
		}
		if domain, ok := strings.CutPrefix(pattern, "*."); ok {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return true
			}
		}
	}
	return false
}

// matchPath matches whole segments: "myorg" covers /myorg and /myorg/repo but not /myorg2.
func matchPath(pattern, path string) bool {
	pattern = strings.Trim(pattern, "/")
	path = strings.TrimPrefix(path, "/")
	return pattern == "" || path == pattern || strings.HasPrefix(path, pattern+"/")
}

func testURL(rawURL string, cfg *Config) {
	target, rule := route(rawURL, cfg)
	def, ok := cfg.Browsers[target.Browser]

	fmt.Printf("URL:     %s\n", rawURL)
	fmt.Printf("Browser: %s\n", target.Browser)
	if target.Profile != "" {
		fmt.Printf("Profile: %s\n", target.Profile)
	}
	if rule != "" {
		fmt.Printf("Rule:    %s\n", rule)
	} else {
		fmt.Printf("Rule:    (none — using default)\n")
	}
	if ok {
		fmt.Printf("Exec:    %s\n", def.Executable())
	} else {
		fmt.Printf("Exec:    (browser %q not found in config)\n", target.Browser)
	}
}
