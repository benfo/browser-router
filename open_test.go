package main

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestOpenWithFallback(t *testing.T) {
	cfg := &Config{
		Default: BrowserTarget{Browser: "edge", Profile: "Home"},
		Rules:   []Rule{{Match: "example.com", Browser: "chrome", Profile: "Work"}},
	}
	ruled := cfg.Rules[0]
	tests := []struct {
		name    string
		cfg     *Config
		broken  []string
		tried   []string
		target  BrowserTarget
		rule    string
		wantErr bool
	}{
		{"rule", cfg, nil, []string{"chrome"}, BrowserTarget{Browser: ruled.Browser, Profile: ruled.Profile}, ruled.Match, false},
		{"default after rule fails", cfg, []string{"chrome"}, []string{"chrome", "edge"}, cfg.Default, "", false},
		{"installed after default fails", cfg, []string{"chrome", "edge"}, []string{"chrome", "edge", "firefox"}, BrowserTarget{Browser: "firefox", Profile: ""}, "", false},
		{"unreadable config", nil, nil, []string{"firefox"}, BrowserTarget{Browser: "firefox", Profile: ""}, "", false},
		{"nothing works", nil, []string{"firefox"}, []string{"firefox"}, BrowserTarget{}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateConfig(t)
			var tried []string
			start := func(target BrowserTarget, _ launchOptions, _ string, _ *Config) error {
				tried = append(tried, target.Browser)
				for _, b := range tt.broken {
					if b == target.Browser {
						return errors.New("won't start")
					}
				}
				return nil
			}
			installed := func() []knownBrowser { return []knownBrowser{known(t, "firefox")} }

			target, rule, err := openWithFallback("https://example.com/?token=secret", tt.cfg, start, installed)
			if (err != nil) != tt.wantErr || target != tt.target || rule != tt.rule {
				t.Errorf("got %v, %q, %v; want %v, %q, error %v", target, rule, err, tt.target, tt.rule, tt.wantErr)
			}
			if !reflect.DeepEqual(tried, tt.tried) {
				t.Errorf("tried %q, want %q", tried, tt.tried)
			}

			path, err := logPath()
			if err != nil {
				t.Fatal(err)
			}
			logged, _ := os.ReadFile(path)
			if len(tt.broken) > 0 != (len(logged) > 0) {
				t.Errorf("unexpected log contents: %q", logged)
			}
			if strings.Contains(string(logged), "secret") {
				t.Errorf("URL leaked into log: %q", logged)
			}
		})
	}
}

func TestRedirectLinkOpensUnchanged(t *testing.T) {
	cfg := &Config{Default: BrowserTarget{Browser: "edge"}, Rules: []Rule{{Match: "github.com", Browser: "chrome"}}}
	var opened string
	start := func(_ BrowserTarget, _ launchOptions, rawURL string, _ *Config) error { opened = rawURL; return nil }
	target, _, err := openWithFallback(safeLink, cfg, start, nil)
	if err != nil || target.Browser != "chrome" || opened != safeLink {
		t.Errorf("opened %q in %q (%v)", opened, target.Browser, err)
	}
}

func TestFallbackStaysPrivate(t *testing.T) {
	isolateConfig(t)
	args := []string{"--app={url}"}
	cfg := &Config{
		Default: BrowserTarget{Browser: "chrome"},
		Rules:   []Rule{{Match: "example.com", Browser: "chrome", Private: true, Args: args}},
	}
	var got []launchOptions
	start := func(_ BrowserTarget, options launchOptions, _ string, _ *Config) error {
		got = append(got, options)
		return errors.New("won't start")
	}
	installed := func() []knownBrowser { return []knownBrowser{known(t, "firefox")} }
	openWithFallback("https://example.com", cfg, start, installed)
	want := []launchOptions{{Private: true, Args: args}, {Private: true}, {Private: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
