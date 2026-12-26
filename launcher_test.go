package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildArgsWithOptions(t *testing.T) {
	const link = "https://example.com/a?b=1"
	def := BrowserDef{Args: []string{"--base"}}
	flags := map[string]string{"chrome": "--incognito", "edge": "--inprivate", "brave": "--incognito", "vivaldi": "--incognito", "firefox": "-private-window"}
	if len(flags) != len(knownBrowsers) {
		t.Error("not every known browser is tested")
	}
	for browser, flag := range flags {
		for _, profile := range []string{"", "Work"} {
			start := []string{"--base"}
			if profile != "" && browser == "firefox" {
				start = append(start, "-P", profile)
			} else if profile != "" {
				start = append(start, "--profile-directory="+profile)
			}
			tests := []struct {
				options launchOptions
				want    []string
			}{
				{launchOptions{}, []string{link}},
				{launchOptions{Private: true}, []string{flag, link}},
				{launchOptions{Args: []string{"--x", "--y"}}, []string{"--x", "--y", link}},
				{launchOptions{Private: true, Args: []string{"--x"}}, []string{"--x", flag, link}},
			}
			if browser != "firefox" {
				tests = append(tests, []struct {
					options launchOptions
					want    []string
				}{
					{launchOptions{Args: []string{"--app={url}"}}, []string{"--app=" + link}},
					{launchOptions{Private: true, Args: []string{"--app={url}"}}, []string{"--app=" + link, flag}},
				}...)
			}
			for _, tt := range tests {
				want := append(append([]string{}, start...), tt.want...)
				if got := buildArgs(BrowserTarget{Browser: browser, Profile: profile}, tt.options, link, def); !reflect.DeepEqual(got, want) {
					t.Errorf("%s/%s %+v: got %q, want %q", browser, profile, tt.options, got, want)
				}
			}
		}
	}
}

func TestLaunchOptionsCheck(t *testing.T) {
	app := []string{"--app={url}"}
	tests := []struct {
		browser string
		options launchOptions
		ok      bool
	}{
		{"chrome", launchOptions{Private: true, Args: app}, true},
		{"firefox", launchOptions{Private: true}, true},
		{"firefox", launchOptions{Private: true, Args: []string{"{url}"}}, false},
		{"firefox", launchOptions{Args: app}, false},
		{"custom", launchOptions{}, true},
		{"custom", launchOptions{Args: app}, true},
		{"custom", launchOptions{Private: true}, false},
	}
	for _, tt := range tests {
		if err := tt.options.check(tt.browser); (err == nil) != tt.ok {
			t.Errorf("%s %+v: %v", tt.browser, tt.options, err)
		}
	}
}

func TestLaunchRefusesPrivateWithoutAFlag(t *testing.T) {
	// The program doesn't exist, so a different error would mean it was started.
	cfg := &Config{Browsers: map[string]BrowserDef{"custom": {Windows: "nosuchprogram", Darwin: "nosuchprogram", Linux: "nosuchprogram"}}}
	err := launch(BrowserTarget{Browser: "custom"}, launchOptions{Private: true}, "https://example.com", cfg)
	if err == nil || !strings.Contains(err.Error(), "private window") {
		t.Errorf("got %v", err)
	}
}
