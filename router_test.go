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
		{"https://github.com/myorg/x", BrowserTarget{Browser: "firefox", Profile: "dev"}, "github.com/myorg"},
		{"https://github.com/other", BrowserTarget{Browser: "chrome", Profile: ""}, "github.com"},
		{"https://example.com", BrowserTarget{Browser: "edge", Profile: ""}, ""},
		{"http://[bad", BrowserTarget{Browser: "edge", Profile: ""}, ""},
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

const (
	safeLink   = "https://eur01.safelinks.protection.outlook.com/?url=https%3A%2F%2Fgithub.com%2Fmyorg%2Frepo%3Fx%3D1&data=05%7C02&reserved=0"
	googleLink = "https://www.google.com/url?q=https://github.com/myorg/repo&sa=D"
)

func TestInnerAddress(t *testing.T) {
	const repo = "https://github.com/myorg/repo"
	nested := "https://nam02.safelinks.protection.outlook.com/?url=" + url.QueryEscape(googleLink)
	deep := repo
	for range maxRedirects + 3 {
		deep = "https://www.google.com/url?q=" + url.QueryEscape(deep)
	}
	tests := []struct{ name, link, want string }{
		{"safe link", safeLink, repo + "?x=1"},
		{"safe link, upper case host", "https://EUR01.SafeLinks.Protection.Outlook.com/?url=" + repo, repo},
		{"safe link, us government", "https://usg01.safelinks.protection.office365.us/?url=" + repo, repo},
		{"teams", "https://statics.teams.cdn.office.net/evergreen-assets/safelinks/1/atp-safelinks.html?url=" + url.QueryEscape(repo) + "&locale=en-us", repo},
		{"google q", googleLink, repo},
		{"google url", "https://google.com/url?sa=t&q=my+search&url=" + url.QueryEscape(repo), repo},
		{"nested", nested, repo},
		{"nested with a bad centre", "https://x.safelinks.protection.outlook.com/?url=" + url.QueryEscape("https://www.google.com/url?q=nope"), "https://www.google.com/url?q=nope"},

		// Routed by their own address
		{"missing", "https://x.safelinks.protection.outlook.com/?data=1", ""},
		{"empty", "https://www.google.com/url?q=", ""},
		{"malformed", "https://x.safelinks.protection.outlook.com/?url=http%3A%2F%2F%5Bbad", ""},
		{"bad escape", "https://x.safelinks.protection.outlook.com/?url=%zz", ""},
		{"no host", "https://www.google.com/url?q=https%3A%2F%2F%2Fpath", ""},
		{"script", "https://www.google.com/url?q=javascript%3Aalert(1)", ""},
		{"file", "https://www.google.com/url?q=file%3A%2F%2Fserver%2Fshare", ""},
		{"other site", "https://example.com/?url=" + repo, ""},
		{"lookalike host", "https://safelinks.protection.outlook.com.evil.com/?url=" + repo, ""},
		{"lookalike suffix", "https://evilsafelinks.protection.outlook.com/?url=" + repo, ""},
		{"google search", "https://www.google.com/search?q=" + repo, ""},
		{"other google site", "https://docs.google.com/url?q=" + repo, ""},
	}
	for _, tt := range tests {
		want := tt.want
		if want == "" {
			want = tt.link
		}
		if got := innerAddress(mustParse(t, tt.link)).String(); got != want {
			t.Errorf("%s: got %q, want %q", tt.name, got, want)
		}
	}
	if got := len(linkAddresses(mustParse(t, deep))); got != maxRedirects+1 {
		t.Errorf("followed %d addresses, want %d", got, maxRedirects+1)
	}
}

func TestRouteRedirectLinks(t *testing.T) {
	cfg := &Config{
		Default: BrowserTarget{Browser: "edge"},
		Rules: []Rule{
			{Match: "*.outlook.com", Browser: "chrome"},
			{Match: "github.com/myorg", Browser: "firefox"},
		},
	}
	other := "https://x.safelinks.protection.outlook.com/?url=https%3A%2F%2Fexample.com"
	unmatched := "https://www.google.com/url?q=https%3A%2F%2Fexample.com"
	tests := []struct {
		link    string
		index   int
		address string
	}{
		{safeLink, 1, "https://github.com/myorg/repo?x=1"}, // beats the rule for the wrapper
		{other, 0, other}, // no rule for the address inside
		{unmatched, -1, "https://example.com"},
		{"https://github.com/myorg", 1, "https://github.com/myorg"},
	}
	for _, tt := range tests {
		if i, address := matchLink(tt.link, cfg); i != tt.index || address != tt.address {
			t.Errorf("%s: got %d, %q; want %d, %q", tt.link, i, address, tt.index, tt.address)
		}
	}
}
