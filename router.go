package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// route returns the target browser and the rule pattern that matched.
// Rule is empty string when the default browser is used.
func route(rawURL string, cfg *Config) (BrowserTarget, string) {
	if i := matchIndex(rawURL, cfg); i >= 0 {
		rule := cfg.Rules[i]
		return BrowserTarget{Browser: rule.Browser, Profile: rule.Profile}, rule.Match
	}
	return cfg.Default, ""
}

// matchIndex returns the index of the first rule that matches, or -1.
func matchIndex(rawURL string, cfg *Config) int {
	u, err := url.Parse(rawURL)
	if err != nil {
		return -1
	}
	for i, rule := range cfg.Rules {
		if matchRule(rule.Match, u) {
			return i
		}
	}
	return -1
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

// validatePattern rejects patterns that matchRule could never match.
func validatePattern(pattern string) error {
	if expr, ok := strings.CutPrefix(pattern, "regex:"); ok {
		if expr == "" {
			return errors.New("regex pattern is empty")
		}
		if _, err := regexp.Compile(expr); err != nil {
			return fmt.Errorf("invalid regex: %w", err)
		}
		return nil
	}

	if strings.Contains(pattern, "://") {
		return fmt.Errorf("invalid pattern %q: leave off the scheme, e.g. example.com/path", pattern)
	}
	rest := strings.TrimPrefix(pattern, "*.")
	host, _, _ := strings.Cut(rest, "/")
	if host == "" {
		return fmt.Errorf("invalid pattern %q: a hostname is required", pattern)
	}
	if strings.ContainsAny(rest, "*?#") || strings.ContainsAny(host, " \t\\") {
		return fmt.Errorf("invalid pattern %q: only a leading *. wildcard is supported, use regex: for anything else", pattern)
	}
	return nil
}

func validateBrowser(name string, cfg *Config) error {
	if _, ok := cfg.Browsers[name]; ok {
		return nil
	}
	return fmt.Errorf("unknown browser %q (configured: %s) — add installed browsers with: browser-router browsers detect --add all",
		name, strings.Join(cfg.browserNames(), ", "))
}

func validateRule(rule Rule, cfg *Config) error {
	if err := validatePattern(rule.Match); err != nil {
		return err
	}
	return validateBrowser(rule.Browser, cfg)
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
		fmt.Printf("Exec:    %s\n", browserExe(target.Browser, def))
	} else {
		fmt.Printf("Exec:    (browser %q not found in config)\n", target.Browser)
	}
}
