package main

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLinkToOpen(t *testing.T) {
	cfg := &Config{Tracking: Tracking{
		Remove: true,
		Params: []string{"ref", "Campaign_*", "*", "", "a*b"},
		Except: []string{"*.bank.com", "example.org/signed", "regex:[bad"},
	}}
	const same = ""
	tests := []struct{ name, link, want string }{
		{"only parameter", "https://example.com/a?utm_source=x", "https://example.com/a"},
		{"no path", "https://example.com?fbclid=x", "https://example.com"},
		{"first", "https://example.com/?gclid=x&b=2&a=1", "https://example.com/?b=2&a=1"},
		{"middle", "https://example.com/?b=2&utm_medium=x&a=1", "https://example.com/?b=2&a=1"},
		{"last, with fragment", "https://example.com/?b=2&utm_x=y#top?utm_source=z&c", "https://example.com/?b=2#top?utm_source=z&c"},
		{"empty fragment", "https://example.com/?utm_x=y#", "https://example.com/#"},
		{"repeated", "https://example.com/?utm_id=1&a=1&utm_id=2&a=2", "https://example.com/?a=1&a=2"},
		{"encoded name", "https://example.com/?%75tm%5Fsource=x&a=1", "https://example.com/?a=1"},
		{"upper case", "https://example.com/?UTM_Source=x&a=1", "https://example.com/?a=1"},
		{"without a value", "https://example.com/?fbclid&a", "https://example.com/?a"},
		{"encoding kept", "HTTPS://Example.com/%7ea/ü?q=a+b%20c%2f&utm_x=1&e=&&r=http://x/?y", "HTTPS://Example.com/%7ea/ü?q=a+b%20c%2f&e=&&r=http://x/?y"},
		{"configured", "https://example.com/?ref=x&campaign_id=1&reference=2", "https://example.com/?reference=2"},
		{"near an excluded path", "https://example.org/other?gclid=1", "https://example.org/other"},

		{"nothing to remove", "https://example.com/?b=%7e&&a=1+2;c&#", same},
		{"no query", "https://example.com/utm_source=x", same},
		{"similar names", "https://example.com/?my_utm_source=1&utm=2&gclid2=3&mkt_tok=4", same},
		{"in a value", "https://example.com/?next=%26utm_source%3Dx", same},
		{"only in the fragment", "https://example.com/#a?utm_source=x", same},
		{"bad encoding", "https://example.com/?utm_%zz=1", same},
		{"semicolons", "https://example.com/?utm_source=x;id=5", same},
		{"excluded site", "https://www.bank.com/?utm_source=x", same},
		{"excluded path", "https://example.org/signed/1?utm_source=x", same},
		{"not a web link", "mailto:a@example.com?utm_source=x", same},
		{"safe link", safeLink + "&utm_source=x", same},
		{"tracking inside a safe link", "https://x.safelinks.protection.outlook.com/?url=" + url.QueryEscape("https://example.com/?utm_source=x"), same},
		{"unreadable safe link", "https://x.safelinks.protection.outlook.com/?data=1&utm_source=x", same},
		{"google redirect", googleLink + "&utm_source=x", same},
		{"unreadable google redirect", "https://www.google.com/url?q=&utm_source=x", same},
	}
	for _, tt := range tests {
		want := tt.want
		if want == same {
			want = tt.link
		}
		if got := cfg.linkToOpen(tt.link); got != want {
			t.Errorf("%s: got %q, want %q", tt.name, got, want)
		}
	}

	link := "https://example.com/?utm_source=x&ref=y"
	cfg.Tracking.Remove = false
	if got := cfg.linkToOpen(link); got != link {
		t.Errorf("changed while off: %q", got)
	}
	if got := defaultConfig().linkToOpen(link); got != link {
		t.Errorf("changed by default: %q", got)
	}
}

func TestTrackingKeepsTheRuleAndCoversFallbacks(t *testing.T) {
	isolateConfig(t)
	cfg := &Config{
		Default:  BrowserTarget{Browser: "edge"},
		Rules:    []Rule{{Match: "regex:utm_source=news", Browser: "chrome"}},
		Tracking: Tracking{Remove: true},
	}
	const link, clean = "https://example.com/?utm_source=news&a=1", "https://example.com/?a=1"
	type opened struct{ browser, link string }
	var got []opened
	start := func(target BrowserTarget, _ launchOptions, rawURL string, _ *Config) error {
		got = append(got, opened{target.Browser, rawURL})
		return errors.New("won't start")
	}
	installed := func() []knownBrowser { return []knownBrowser{known(t, "firefox")} }

	openWithFallback(link, cfg, start, installed)
	if want := []opened{{"chrome", clean}, {"edge", clean}, {"firefox", clean}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	got = nil
	openWithFallback(link, nil, start, installed)
	if want := []opened{{"firefox", link}}; !reflect.DeepEqual(got, want) {
		t.Errorf("without a config: got %v, want %v", got, want)
	}
}

func TestRulesTestShowsTheLinkThatOpens(t *testing.T) {
	cfg := defaultConfig()
	cfg.Tracking.Remove = true
	output := func(link string) string {
		path := filepath.Join(t.TempDir(), "out")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		stdout := os.Stdout
		os.Stdout = f
		testURL(link, cfg)
		os.Stdout = stdout
		f.Close()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := output("https://example.com/?utm_source=x&a=1"); !strings.Contains(got, "Opens:   https://example.com/?a=1\n") {
		t.Errorf("cleaned link missing:\n%s", got)
	}
	if got := output("https://example.com/?a=1"); strings.Contains(got, "Opens:") {
		t.Errorf("shown for an unchanged link:\n%s", got)
	}
}
