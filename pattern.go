//go:build !handler

package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// ── comparing patterns ────────────────────────────────────────────────────────

// plainPattern is a parsed pattern of any kind except regex.
type plainPattern struct {
	wild             bool
	host, port, path string
}

func isRegex(pattern string) bool { return strings.HasPrefix(pattern, "regex:") }

func parsePattern(pattern string) plainPattern {
	var p plainPattern
	host, path, _ := strings.Cut(pattern, "/")
	p.path = strings.Trim(path, "/")
	host, p.wild = strings.CutPrefix(strings.ToLower(host), "*.")
	if h, port, err := net.SplitHostPort(host); err == nil {
		host, p.port = h, port
	}
	p.host = strings.Trim(host, "[]")
	return p
}

// covers reports whether a matches everything b matches. It is false when that
// can't be known, which is the case for any two different regexes.
func covers(a, b string) bool {
	if isRegex(a) || isRegex(b) {
		return a == b
	}
	p, q := parsePattern(a), parsePattern(b)
	host := p.host == q.host && (p.wild || !q.wild) ||
		p.wild && strings.HasSuffix(q.host, "."+p.host)
	return host && (p.port == "" || p.port == q.port) && matchPath(p.path, q.path)
}

func samePattern(a, b string) bool { return covers(a, b) && covers(b, a) }

// blockedBy returns the index of an earlier rule that stops rule i from ever
// running, or -1.
func blockedBy(rules []Rule, i int) int {
	return slices.IndexFunc(rules[:i], func(r Rule) bool { return covers(r.Match, rules[i].Match) })
}

// ── placing rules ─────────────────────────────────────────────────────────────

type rulePlan struct {
	cfg      *Config // the config with the rule in place
	index    int
	replaced *Rule // the rule this one updates, if any
}

// planRule works out the config that saving rule would produce. edit is the
// index of the rule being edited, or -1. Links are used to see whether regexes,
// which can't be compared, overlap.
func planRule(cfg *Config, rule Rule, edit int, links []string) (rulePlan, error) {
	if err := validateRule(rule, cfg); err != nil {
		return rulePlan{}, err
	}
	next := *cfg
	next.Rules = slices.Clone(cfg.Rules)
	same := slices.IndexFunc(cfg.Rules, func(r Rule) bool { return samePattern(r.Match, rule.Match) })

	switch {
	case edit >= 0 && same >= 0 && same != edit && !samePattern(cfg.Rules[edit].Match, rule.Match):
		return rulePlan{}, fmt.Errorf("rule #%d already uses this pattern", same+1)
	case edit >= 0:
		next.Rules[edit] = rule
		return rulePlan{&next, edit, &cfg.Rules[edit]}, nil
	case same >= 0:
		rule.Description = cfg.Rules[same].Description
		next.Rules[same] = rule
		return rulePlan{&next, same, &cfg.Rules[same]}, nil
	}
	index := placeRule(cfg.Rules, rule.Match, links)
	next.Rules = slices.Insert(next.Rules, index, rule)
	return rulePlan{&next, index, nil}, nil
}

// placeRule puts a new rule just above the first one that would block it, so
// that it runs without getting in the way of more specific rules.
func placeRule(rules []Rule, pattern string, links []string) int {
	var matched []*url.URL
	for _, link := range links {
		if u, err := url.Parse(link); err == nil && matchRule(pattern, u) {
			matched = append(matched, u)
		}
	}
	for i, r := range rules {
		if covers(r.Match, pattern) {
			return i
		}
		if isRegex(r.Match) || isRegex(pattern) {
			if slices.ContainsFunc(matched, func(u *url.URL) bool { return matchRule(r.Match, u) }) {
				return i
			}
		}
	}
	if isRegex(pattern) && len(matched) == 0 {
		return 0 // no way to tell what would block it
	}
	return len(rules)
}

// ── sliding along a link ──────────────────────────────────────────────────────

// linkStop is one position when sliding along a link: a pattern, and the part of
// the shown link it covers.
type linkStop struct {
	pattern  string
	from, to int // columns in linkText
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

// linkText is the link as shown on screen, without any username and password.
func linkText(u *url.URL) string {
	text := u.Scheme + "://" + u.Host + u.Path
	if u.RawQuery != "" {
		text += "?" + u.RawQuery
	}
	return printable(text)
}

func isLocalHost(host string) bool {
	return net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost")
}

// siteOf returns the domain someone can register, e.g. example.co.uk, or "" for
// local addresses and shared domains such as github.io.
func siteOf(host string) string {
	if isLocalHost(host) {
		return ""
	}
	site, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return ""
	}
	return site
}

// linkStops returns the patterns for a link from widest to narrowest, and the
// one to start on.
func linkStops(u *url.URL) (stops []linkStop, start int) {
	host := strings.ToLower(u.Hostname())
	hostPort := strings.ToLower(u.Host)
	hostStart := textWidth(u.Scheme + "://")
	hostEnd := hostStart + textWidth(strings.TrimSuffix(u.Host, ":"+u.Port()))
	end := hostStart + textWidth(u.Host)

	add := func(pattern string, from, to int) bool {
		if validatePattern(pattern) != nil || !matchRule(pattern, u) {
			return false
		}
		stops = append(stops, linkStop{pattern, from, to})
		return true
	}

	// *.example.com, *.team.example.com, ...
	if site := siteOf(host); site != "" {
		domain := site
		for {
			if domain != host || domain == site {
				add("*."+domain, hostEnd-textWidth(domain), hostEnd)
			}
			if domain == host {
				break
			}
			rest := strings.TrimSuffix(host, "."+domain)
			domain = rest[strings.LastIndex(rest, ".")+1:] + "." + domain
		}
	}

	add(host, hostStart, hostEnd)
	start = len(stops) - 1
	if u.Port() != "" && add(hostPort, hostStart, end) && isLocalHost(host) {
		start = len(stops) - 1
	}
	if bare, ok := strings.CutPrefix(host, "www."); ok {
		if i := slices.IndexFunc(stops, func(s linkStop) bool { return s.pattern == "*."+bare }); i >= 0 {
			start = i
		}
	}

	path := ""
	for _, segment := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		path += "/" + segment
		if segment == "" || !add(hostPort+path, hostStart, end+textWidth(path)) {
			break
		}
	}
	return stops, max(start, 0)
}

// patternStops is linkStops for a saved pattern, starting on the pattern itself.
// It returns a link to show it on, or nil for patterns that can't slide.
func patternStops(pattern string) (u *url.URL, stops []linkStop, start int) {
	if isRegex(pattern) || validatePattern(pattern) != nil {
		return nil, nil, 0
	}
	u, err := parseLink("https://" + strings.TrimSuffix(strings.TrimPrefix(pattern, "*."), "/"))
	if err != nil {
		return nil, nil, 0
	}

	// Keep what is wider or narrower than the pattern, with the pattern between.
	all, _ := linkStops(u)
	own := linkStop{pattern, textWidth("https://"), textWidth(linkText(u))}
	var narrower []linkStop
	for _, s := range all {
		switch {
		case samePattern(s.pattern, pattern):
		case covers(s.pattern, pattern):
			stops = append(stops, s)
		case covers(pattern, s.pattern):
			narrower = append(narrower, s)
		}
	}
	return u, append(append(stops, own), narrower...), len(stops)
}

// exampleLinks makes up links on both sides of a pattern's edge.
func exampleLinks(pattern string) []string {
	if isRegex(pattern) || validatePattern(pattern) != nil {
		return nil
	}
	p := parsePattern(pattern)
	withPort := func(host, port string) string {
		if port != "" {
			return net.JoinHostPort(host, port)
		}
		if strings.Contains(host, ":") {
			return "[" + host + "]"
		}
		return host
	}
	host, path := withPort(p.host, p.port), ""
	if p.path != "" {
		path = "/" + p.path
	}

	// Inside
	links := []string{host + path + "/another-page"}
	if p.wild {
		links = append(links, "another."+host+path)
	}
	links = append(links, host+path)

	// Just outside
	if path != "" {
		links = append(links, host+path[:strings.LastIndex(path, "/")]+"/something-else")
	}
	if p.port != "" {
		other := "4000"
		if p.port == other {
			other = "4001"
		}
		links = append(links, withPort(p.host, other)+path)
	}
	if site := siteOf(p.host); site != "" && !p.wild {
		links = append(links, "another."+site+path)
	}
	links = append(links, "another-site.com")

	for i := range links {
		links[i] = "https://" + links[i]
	}
	return links
}
