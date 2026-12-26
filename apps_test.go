package main

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// setInstalledApps makes only the apps with these schemes look installed.
func setInstalledApps(t *testing.T, schemes ...string) {
	t.Helper()
	old := checkScheme
	t.Cleanup(func() { checkScheme = old })
	checkScheme = func(scheme string) error {
		if slices.Contains(schemes, scheme) {
			return nil
		}
		return errors.New("not installed")
	}
}

func TestAppAddress(t *testing.T) {
	const join = "zoommtg://zoom.us/join?action=join&confno="
	const thread = "/l/meetup-join/19%3ameeting_Abc%40thread.v2/0?context=%7b%22Tid%22%3a%22a%22%7d"
	tests := []struct{ app, link, want string }{
		{"zoom", "https://zoom.us/j/1234567890", join + "1234567890"},
		{"zoom", "http://zoom.us/j/123/", join + "123"},
		{"zoom", "https://US06web.Zoom.us/j/123?pwd=aB.1&from=addon#success", "zoommtg://us06web.zoom.us/join?action=join&confno=123&pwd=aB.1"},
		{"zoom", "https://zoom.us/j/123?pwd=a%2Bb%26action%3Dstart&uname=A%20B", join + "123&pwd=a%2Bb%26action%3Dstart&uname=A%20B"},
		{"zoom", "https://zoom.us/j/123?pwd=%22%20--other", join + "123&pwd=%22%20--other"},
		{"zoom", "https://zoom.us/w/123?tk=t.k&pwd=p", join + "123&pwd=p&tk=t.k"},
		{"zoom", "https://www.google.com/url?q=https%3A%2F%2Fzoom.us%2Fj%2F123%3Fpwd%3Dx", join + "123&pwd=x"},

		{"zoom", "https://zoom.us/w/123", ""}, // sign-up page
		{"zoom", "https://zoom.us/j/123?zak=x", ""},
		{"zoom", "https://zoom.us/", ""},
		{"zoom", "https://zoom.us/account", ""},
		{"zoom", "https://zoom.us/my/name", ""},
		{"zoom", "https://zoom.us/wc/join/123", ""},
		{"zoom", "https://zoom.us/j/12a", ""},
		{"zoom", "https://zoom.us/j/123/extra", ""},
		{"zoom", "https://zoom.us:8443/j/123", ""},
		{"zoom", "https://notzoom.us/j/123", ""},
		{"zoom", "https://zoom.us.evil.com/j/123", ""},
		{"zoom", "https://zoom.us@evil.com/j/123", ""},
		{"zoom", "zoommtg://zoom.us/join?confno=123", ""},
		{"zoom", "http://[bad", ""},

		{"teams", "https://teams.microsoft.com" + thread, "msteams:" + thread},
		{"teams", "https://Teams.cloud.microsoft/meet/123?p=aBc", "msteams:/meet/123?p=aBc"},
		{"teams", "https://teams.microsoft.com/", ""},
		{"teams", "https://teams.microsoft.com/l/channel/x", ""},
		{"teams", "https://teams.microsoft.com/l/meetup-join/", ""},
		{"teams", "https://teams.microsoft.com/l/meetup-join/../chat/0", ""},
		{"teams", "https://teams.microsoft.com/l/meetup-join/%2e%2e/chat/0", ""},
		{"teams", `https://teams.microsoft.com/meet/123?p="%20--other`, ""},
		{"teams", "https://teams.microsoft.com/meet/123?p=a b", ""},
		{"teams", "https://teams.live.com/meet/123?p=x", ""},
		{"teams", "https://zoom.us/j/123", ""},

		{"", "https://zoom.us/j/123", ""},
		{"nosuchapp", "https://zoom.us/j/123", ""},
	}
	for _, tt := range tests {
		if got := appAddress(tt.app, tt.link); got != tt.want {
			t.Errorf("%s %s: got %q, want %q", tt.app, tt.link, got, tt.want)
		}
	}
}

func TestRouteToApp(t *testing.T) {
	cfg := &Config{
		Default: BrowserTarget{Browser: "chrome"},
		Rules: []Rule{
			{Match: "*.zoom.us", App: "zoom", Browser: "edge", Profile: "Work"},
			{Match: "teams.microsoft.com", App: "teams"},
			{Match: "regex:.*meet.*", App: "zoom"}, // the pattern can't widen what an app opens
		},
	}
	tests := []struct {
		link string
		want BrowserTarget
	}{
		{"https://zoom.us/j/123", BrowserTarget{App: "zoom"}},
		{"https://zoom.us/account", BrowserTarget{Browser: "edge", Profile: "Work"}},
		{"https://teams.microsoft.com/meet/123", BrowserTarget{App: "teams"}},
		{"https://teams.microsoft.com/", cfg.Default},
		{"https://evil.com/meet/j/123", cfg.Default},
	}
	for _, tt := range tests {
		if got, rule := route(tt.link, cfg); got != tt.want || rule == "" {
			t.Errorf("%s: got %+v, rule %q; want %+v", tt.link, got, rule, tt.want)
		}
	}
}

func TestAppFallsBackToBrowser(t *testing.T) {
	const meeting = "https://zoom.us/j/123?pwd=secret"
	tests := []struct {
		name   string
		rule   Rule
		broken []string
		tried  []BrowserTarget
	}{
		{"app starts", Rule{App: "zoom", Browser: "edge"}, nil, []BrowserTarget{{App: "zoom"}}},
		{"rule's browser", Rule{App: "zoom", Browser: "edge"}, []string{"zoom"}, []BrowserTarget{{App: "zoom"}, {Browser: "edge"}}},
		{"default browser", Rule{App: "zoom"}, []string{"zoom"}, []BrowserTarget{{App: "zoom"}, {Browser: "chrome"}}},
		{"default after rule's browser", Rule{App: "zoom", Browser: "edge"}, []string{"zoom", "edge"}, []BrowserTarget{{App: "zoom"}, {Browser: "edge"}, {Browser: "chrome"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateConfig(t)
			tt.rule.Match = "zoom.us"
			cfg := &Config{Default: BrowserTarget{Browser: "chrome"}, Rules: []Rule{tt.rule}}
			var tried []BrowserTarget
			start := func(target BrowserTarget, _ launchOptions, link string, _ *Config) error {
				tried = append(tried, target)
				if link != meeting {
					t.Errorf("got link %q", link)
				}
				if slices.Contains(tt.broken, target.App+target.Browser) {
					return errors.New("won't start")
				}
				return nil
			}
			target, _, err := openWithFallback(meeting, cfg, start, nil)
			if err != nil || !reflect.DeepEqual(tried, tt.tried) || target != tried[len(tried)-1] {
				t.Errorf("tried %+v, opened in %+v (%v), want %+v", tried, target, err, tt.tried)
			}
			path, err := logPath()
			if err != nil {
				t.Fatal(err)
			}
			logged, _ := os.ReadFile(path)
			if strings.Contains(string(logged), "secret") || strings.Contains(string(logged), "zoom app") != (len(tt.broken) > 0) {
				t.Errorf("log: %q", logged)
			}
		})
	}
}

func TestLaunchAppRefusals(t *testing.T) {
	setInstalledApps(t) // so nothing can really start
	for _, tt := range []struct{ app, link, want string }{
		{"zoom", "https://zoom.us/j/123?pwd=secret", "not installed"},
		{"zoom", "https://zoom.us/account?x=secret", "can't open this link"},
		{"calc", "https://zoom.us/j/123?pwd=secret", "unknown app"},
	} {
		err := launch(BrowserTarget{App: tt.app}, launchOptions{}, tt.link, &Config{})
		if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s %s: got %v", tt.app, tt.link, err)
		}
	}
}

func TestValidateAppRule(t *testing.T) {
	cfg := defaultConfig()
	tests := []struct {
		rule Rule
		ok   bool
	}{
		{Rule{App: "zoom"}, true},
		{Rule{App: "teams", Browser: "edge", Profile: "Work", Private: true}, true},
		{Rule{App: "zoom", Private: true}, true},
		{Rule{App: "zoommtg"}, false},
		{Rule{App: "zoom", Browser: "nosuchbrowser"}, false},
		{Rule{App: "zoom", Profile: "Work"}, false},
		{Rule{}, false},
	}
	for _, tt := range tests {
		tt.rule.Match = "example.com"
		if err := validateRule(tt.rule, cfg); (err == nil) != tt.ok {
			t.Errorf("%+v: %v", tt.rule, err)
		}
	}
}

func TestRuleConfigFormat(t *testing.T) {
	for _, want := range []string{
		"match: a.com\nbrowser: edge\nprofile: Work\n", // as before apps were added
		"match: '*.zoom.us'\napp: zoom\n",
		"match: '*.zoom.us'\napp: zoom\nbrowser: edge\n",
	} {
		var rule Rule
		if err := yaml.Unmarshal([]byte(want), &rule); err != nil {
			t.Fatal(err)
		}
		if got, err := yaml.Marshal(rule); err != nil || string(got) != want {
			t.Errorf("got %q (%v), want %q", got, err, want)
		}
	}
}
