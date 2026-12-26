package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// route returns the target app or browser and the rule pattern that matched.
// Rule is empty string when the default browser is used.
func route(rawURL string, cfg *Config) (BrowserTarget, string) {
	if i := matchIndex(rawURL, cfg); i >= 0 {
		rule := cfg.Rules[i]
		if appAddress(rule.App, rawURL) != "" {
			return BrowserTarget{App: rule.App}, rule.Match
		}
		return rule.browserTarget(cfg), rule.Match
	}
	return cfg.Default, ""
}

// matchIndex returns the index of the first rule that matches, or -1.
func matchIndex(rawURL string, cfg *Config) int {
	i, _ := matchLink(rawURL, cfg)
	return i
}

// matchLink is matchIndex, and also returns the address that decided it. That
// differs from rawURL when it is a redirect link: rules are tried on the address
// inside first, then on the redirect link itself.
func matchLink(rawURL string, cfg *Config) (int, string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return -1, rawURL
	}
	text := func(address *url.URL) string {
		if address == u {
			return rawURL
		}
		return address.String()
	}
	addresses := linkAddresses(u)
	for _, address := range addresses {
		for i, rule := range cfg.Rules {
			if matchRule(rule.Match, address) {
				return i, text(address)
			}
		}
	}
	return -1, text(addresses[0])
}

// parseLink accepts only web links, which can never be valid patterns.
func parseLink(text string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(text))
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("not a web link")
	}
	return u, nil
}

// maxRedirects limits how many redirect links inside each other are followed.
const maxRedirects = 5

// linkAddresses returns the addresses a link carries, innermost first and the
// link itself last.
func linkAddresses(u *url.URL) []*url.URL {
	addresses := []*url.URL{u}
	for range maxRedirects {
		inner := unwrapRedirect(addresses[0])
		if inner == nil {
			break
		}
		addresses = append([]*url.URL{inner}, addresses...)
	}
	return addresses
}

func innerAddress(u *url.URL) *url.URL { return linkAddresses(u)[0] }

// redirectParams returns the parameters that can hold the address inside a known
// kind of redirect link, or nil for any other link.
func redirectParams(u *url.URL) []string {
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil
	}
	switch host := strings.ToLower(u.Hostname()); {
	case strings.HasSuffix(host, ".safelinks.protection.outlook.com"),
		strings.HasSuffix(host, ".safelinks.protection.office365.us"),
		host == "statics.teams.cdn.office.net" && strings.HasSuffix(u.Path, "/atp-safelinks.html"):
		return []string{"url"}
	case (host == "google.com" || host == "www.google.com") && u.Path == "/url":
		return []string{"url", "q"} // q can also hold the search terms
	}
	return nil
}

// unwrapRedirect returns the address inside a known kind of redirect link, or nil.
// Only the link itself is read, so nothing goes over the network.
func unwrapRedirect(u *url.URL) *url.URL {
	query := u.Query()
	for _, param := range redirectParams(u) {
		if inner, err := parseLink(query.Get(param)); err == nil {
			return inner
		}
	}
	return nil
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
	if rule.App != "" {
		if err := validateApp(rule.App); err != nil {
			return err
		}
	}
	if rule.App == "" || rule.Browser != "" {
		if err := validateBrowser(rule.Browser, cfg); err != nil {
			return err
		}
	} else if rule.Profile != "" {
		return errors.New("a profile needs a browser")
	}
	return rule.options().check(rule.browserTarget(cfg).Browser)
}

func testURL(rawURL string, cfg *Config) {
	target, rule := route(rawURL, cfg)

	fmt.Printf("URL:     %s\n", rawURL)
	if _, address := matchLink(rawURL, cfg); address != rawURL {
		fmt.Printf("Inside:  %s\n", address)
	}
	if app, ok := findApp(target.App); ok {
		fmt.Printf("App:     %s\n", app.Label)
		fmt.Printf("Opens:   %s\n", appAddress(app.Name, rawURL))
		fmt.Printf("Rule:    %s\n", rule)
		if err := app.problem(); err != nil {
			fmt.Printf("Problem: %v, so a browser is used\n", err)
		}
		fmt.Printf("Else:    %s\n", cfg.Rules[matchIndex(rawURL, cfg)].browserTarget(cfg).text())
		return
	}
	def, ok := cfg.Browsers[target.Browser]
	if link := cfg.linkToOpen(rawURL); link != rawURL {
		fmt.Printf("Opens:   %s\n", link)
	}
	fmt.Printf("Browser: %s\n", target.Browser)
	if target.Profile != "" {
		fmt.Printf("Profile: %s\n", target.Profile)
	}
	if rule != "" {
		fmt.Printf("Rule:    %s\n", rule)
		matched := cfg.Rules[matchIndex(rawURL, cfg)]
		if matched.App != "" {
			fmt.Printf("App:     %s can't open this link\n", matched.App)
		}
		options := matched.options()
		if text := options.String(); text != "" {
			fmt.Printf("Options: %s\n", text)
		}
		if err := options.check(target.Browser); err != nil {
			fmt.Printf("Problem: %v, so another browser is used\n", err)
		}
	} else {
		fmt.Printf("Rule:    (none — using default)\n")
	}
	if ok {
		fmt.Printf("Exec:    %s\n", browserExe(target.Browser, def))
	} else {
		fmt.Printf("Exec:    (browser %q not found in config)\n", target.Browser)
	}
}
