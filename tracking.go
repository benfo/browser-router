package main

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Tracking removes parameters that identify where a click came from.
type Tracking struct {
	Remove bool     `yaml:"remove"`
	Params []string `yaml:"params,omitempty"` // removed as well as trackingParams
	Except []string `yaml:"except,omitempty"` // sites to leave alone, as rule patterns
}

// trackingParams are always removed. A trailing * matches any ending. Marketo's
// mkt_tok is left out, as unsubscribe pages can need it.
var trackingParams = []string{
	"utm_*",
	"fbclid", "igshid", // Facebook, Instagram
	"gclid", "gclsrc", "dclid", "gbraid", "wbraid", // Google
	"msclkid", "twclid", "ttclid", "yclid", // Microsoft, X, TikTok, Yandex
	"mc_cid", "mc_eid", // Mailchimp
	"_hsenc", "_hsmi", // HubSpot
}

// linkToOpen returns the link without tracking parameters, if the config asks
// for that. The query is cut as text, since encoding it again could change parts
// that a site depends on.
func (c *Config) linkToOpen(rawURL string) string {
	if !c.Tracking.Remove {
		return rawURL
	}
	u, err := parseLink(rawURL)
	if err != nil || redirectParams(u) != nil {
		return rawURL
	}
	if slices.ContainsFunc(c.Tracking.Except, func(pattern string) bool { return matchRule(pattern, u) }) {
		return rawURL
	}

	rest, fragment, hasFragment := strings.Cut(rawURL, "#")
	base, query, _ := strings.Cut(rest, "?")
	params := strings.Split(query, "&")
	kept := slices.DeleteFunc(slices.Clone(params), c.Tracking.removes)
	if len(kept) == len(params) {
		return rawURL
	}
	if len(kept) > 0 {
		base += "?" + strings.Join(kept, "&")
	}
	if hasFragment {
		base += "#" + fragment
	}
	return base
}

// removes reports whether a raw name=value pair is a tracking parameter.
func (t Tracking) removes(param string) bool {
	if strings.Contains(param, ";") {
		return false // some sites separate parameters with it, so this may be several
	}
	name, _, _ := strings.Cut(param, "=")
	name, err := url.QueryUnescape(name)
	if err != nil {
		return false
	}
	name = strings.ToLower(name)
	matches := func(pattern string) bool {
		if validateParam(pattern) != nil {
			return false
		}
		prefix, wild := strings.CutSuffix(strings.ToLower(pattern), "*")
		return name == prefix || wild && strings.HasPrefix(name, prefix)
	}
	return slices.ContainsFunc(trackingParams, matches) || slices.ContainsFunc(t.Params, matches)
}

func validateParam(pattern string) error {
	name := strings.TrimSuffix(pattern, "*")
	if name == "" {
		return errors.New("a parameter name is required")
	}
	if strings.ContainsAny(name, "*?&=# ") {
		return fmt.Errorf("invalid parameter %q: use only its name, with an optional * at the end", pattern)
	}
	return nil
}
