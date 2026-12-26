//go:build !handler

package main

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var testProfiles = map[string][]BrowserProfile{
	"chrome":  {{"Default", "Personal"}, {"Profile 1", "Work"}},
	"edge":    {},
	"firefox": {{"x.dev", "dev"}},
}

func newTestUI(t *testing.T, rules ...Rule) *uiModel {
	t.Helper()
	isolateConfig(t)
	setInstalledApps(t)
	cfg := defaultConfig()
	cfg.Rules = append(cfg.Rules, rules...)
	if err := saveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	m := newUIModel(cfg)
	m.profiles = testProfiles
	return m
}

var specialKeys = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter},
	"esc":   {Code: tea.KeyEscape},
	"tab":   {Code: tea.KeyTab},
	"up":    {Code: tea.KeyUp},
	"down":  {Code: tea.KeyDown},
	"left":  {Code: tea.KeyLeft},
	"right": {Code: tea.KeyRight},
}

// press sends named keys; anything else is typed character by character.
func press(m *uiModel, keys ...string) {
	for _, key := range keys {
		if msg, ok := specialKeys[key]; ok {
			m.Update(msg)
			continue
		}
		for _, r := range key {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

func savedRules(t *testing.T) []Rule {
	t.Helper()
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Rules
}

func wantRules(t *testing.T, want ...Rule) {
	t.Helper()
	got := savedRules(t)
	if len(got) != len(want) {
		t.Fatalf("saved rules = %+v, want %+v", got, want)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("rule %d = %+v, want %+v", i+1, got[i], want[i])
		}
	}
}

var (
	ruleA = Rule{Match: "a.com", Browser: "chrome", Profile: "Profile 1", Description: "keep me"}
	ruleB = Rule{Match: "b.com", Browser: "edge"}
)

func paste(m *uiModel, text string) { m.Update(tea.PasteMsg{Content: text}) }

func screen(m *uiModel) string { return ansi.Strip(m.render()) }

func wantScreen(t *testing.T, m *uiModel, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(screen(m), text) {
			t.Errorf("%q is not on screen:\n%s", text, screen(m))
		}
	}
}

// Targets, in order: chrome Personal, chrome Work, chrome (the default), edge, firefox dev.

func TestUIPasteSlideNumberEnter(t *testing.T) {
	m := newTestUI(t, ruleA, Rule{Match: "github.com", Browser: "edge"})
	paste(m, " https://github.com/myorg/repo/pull/7?x=1\n")
	wantScreen(t, m, "Now   edge, because of rule #2 github.com", "updates #2, now edge")
	press(m, "right")
	wantScreen(t, m, "goes in at #2, above github.com", "github.com/something-else", "stays in edge")
	press(m, "2", "enter")
	wantRules(t, ruleA, Rule{Match: "github.com/myorg", Browser: "chrome", Profile: "Work"}, Rule{Match: "github.com", Browser: "edge"})
	if m.panel != nil || m.cursor[tabRules] != 1 {
		t.Errorf("panel open = %v, cursor = %d", m.panel != nil, m.cursor[tabRules])
	}
}

func TestUICheckingALinkChangesNothing(t *testing.T) {
	m := newTestUI(t, ruleA)
	paste(m, "https://a.com/x")
	wantScreen(t, m, "Now   chrome / Work, because of rule #1 a.com")
	press(m, "enter")
	if m.panel == nil || !m.statusBad {
		t.Error("saved without choosing a different target")
	}
	press(m, "esc")
	wantRules(t, ruleA)
}

func TestUISlideStopsAtTheEnds(t *testing.T) {
	m := newTestUI(t)
	paste(m, "https://docs.google.com/document")
	press(m, "left", "left", "left")
	if got := m.panel.pattern(); got != "*.google.com" {
		t.Errorf("widest = %q", got)
	}
	press(m, "right", "right", "right", "right", "right")
	if got := m.panel.pattern(); got != "docs.google.com/document" {
		t.Errorf("narrowest = %q", got)
	}
}

func TestUIUpdatesExistingRule(t *testing.T) {
	m := newTestUI(t, ruleA, ruleB)
	paste(m, "https://a.com/x")
	press(m, "4", "enter")
	wantRules(t, Rule{Match: "a.com", Browser: "edge", Description: "keep me"}, ruleB)
}

func TestUIWarnsWhenAMoreSpecificRuleWins(t *testing.T) {
	m := newTestUI(t, Rule{Match: "github.com/myorg", Browser: "firefox", Profile: "dev"})
	paste(m, "https://github.com/myorg/x")
	wantScreen(t, m, "This link would still open in firefox / dev, because of rule #1 github.com/myorg")
}

func TestUITypedLink(t *testing.T) {
	m := newTestUI(t)
	press(m, "a", "https://q.com/jk")
	wantScreen(t, m, "Press enter to choose how much of it to match")
	press(m, "enter", "right", "4", "enter")
	wantRules(t, Rule{Match: "q.com/jk", Browser: "edge"})
}

func TestUITypedPattern(t *testing.T) {
	m := newTestUI(t, ruleA)
	// q, j, k and digits are typed, not treated as shortcuts
	press(m, "a", "q1.com/jk", "up", "enter")
	wantRules(t, ruleA, Rule{Match: "q1.com/jk", Browser: "chrome", Profile: "Work"})
}

func TestUIShowsMistakesWhileTyping(t *testing.T) {
	m := newTestUI(t, ruleA)
	for pattern, message := range map[string]string{"regex:[bad": "invalid regex", "exam*ple.com": "only a leading *. wildcard"} {
		press(m, "a", pattern)
		wantScreen(t, m, message)
		press(m, "enter")
		if m.panel == nil {
			t.Errorf("%q was accepted", pattern)
		}
		press(m, "esc")
	}
	press(m, "a", "enter", "esc")
	wantRules(t, ruleA)
}

func TestUIEditPatternByHand(t *testing.T) {
	m := newTestUI(t)
	paste(m, "https://github.com/myorg/x")
	press(m, "right", "e", "2")
	wantScreen(t, m, "github.com/myorg2", "✗ github.com/myorg/x")
	press(m, "up", "enter")
	wantRules(t, Rule{Match: "github.com/myorg2", Browser: "chrome", Profile: "Work"})
}

func TestUIEditRule(t *testing.T) {
	m := newTestUI(t, ruleA, ruleB)
	press(m, "e", "enter")
	wantRules(t, ruleA, ruleB) // unchanged

	press(m, "e", "e", "x", "enter") // by hand
	edited := ruleA
	edited.Match = "a.comx"
	wantRules(t, edited, ruleB)

	press(m, "e", "4", "enter") // only the browser
	edited.Browser, edited.Profile = "edge", ""
	wantRules(t, edited, ruleB)
}

func TestUIEditSlides(t *testing.T) {
	rule := Rule{Match: "github.com/myorg", Browser: "edge", Description: "keep me"}
	m := newTestUI(t, ruleA, rule)
	press(m, "down", "e")
	wantScreen(t, m, "Edit rule #2", "Was   github.com/myorg → edge", "edge   ← now")
	press(m, "left", "enter")
	rule.Match = "github.com"
	wantRules(t, ruleA, rule)

	// A pasted link starts on the rule as it is, and narrows that rule.
	press(m, "e")
	paste(m, "https://github.com/team/repo")
	if got := m.panel.pattern(); got != "github.com" {
		t.Errorf("starts on %q", got)
	}
	press(m, "right", "enter")
	rule.Match = "github.com/team"
	wantRules(t, ruleA, rule)
}

func TestUIEditWarnsAboutOtherRules(t *testing.T) {
	m := newTestUI(t, Rule{Match: "github.com/a", Browser: "edge"}, Rule{Match: "github.com/b", Browser: "chrome"})
	press(m, "e", "left")
	wantScreen(t, m, "Rule #2 github.com/b would never run")
	press(m, "esc", "down", "e", "e")
	for range len("b") {
		m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	press(m, "a")
	wantScreen(t, m, "rule #1 already uses this pattern")
	press(m, "enter", "esc")
	wantRules(t, Rule{Match: "github.com/a", Browser: "edge"}, Rule{Match: "github.com/b", Browser: "chrome"})
}

func TestUIEditRegexIsText(t *testing.T) {
	rule := Rule{Match: "regex:a", Browser: "edge"}
	m := newTestUI(t, rule)
	press(m, "e", "1", "enter")
	rule.Match = "regex:a1"
	wantRules(t, rule)
}

func TestUIMarksRulesThatNeverRun(t *testing.T) {
	m := newTestUI(t, Rule{Match: "github.com/x", Browser: "edge"}, Rule{Match: "github.com", Browser: "chrome"})
	if strings.Contains(screen(m), "never runs") {
		t.Error("marked before anything was wrong")
	}
	press(m, "J")
	wantScreen(t, m, "never runs: see #1")
}

func TestUIKeepsUnknownProfile(t *testing.T) {
	rule := Rule{Match: "a.com", Browser: "chrome", Profile: "Other machine"}
	m := newTestUI(t, rule)
	press(m, "e", "enter")
	wantRules(t, rule)
}

func TestUIMoveAndDelete(t *testing.T) {
	m := newTestUI(t, ruleA, ruleB)
	press(m, "K") // already first
	wantRules(t, ruleA, ruleB)
	press(m, "J")
	wantRules(t, ruleB, ruleA)
	press(m, "J") // can't move below the default
	wantRules(t, ruleB, ruleA)

	press(m, "d", "n")
	wantRules(t, ruleB, ruleA)
	press(m, "d", "y")
	wantRules(t, ruleB)
	press(m, "down", "d", "y") // the default row can't be deleted
	wantRules(t, ruleB)
}

func TestUISetDefault(t *testing.T) {
	m := newTestUI(t)
	press(m, "enter", "5", "enter")
	want := BrowserTarget{Browser: "firefox", Profile: "dev"}
	if cfg, _ := loadConfig(); cfg.Default != want {
		t.Errorf("default = %+v, want %+v (%s)", cfg.Default, want, m.status)
	}
}

func TestUIDoesNotOverwriteOutsideChanges(t *testing.T) {
	m := newTestUI(t, ruleA)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Rules = append([]Rule{ruleB}, cfg.Rules...)
	if err := saveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	press(m, "d", "y")
	wantRules(t, ruleB, ruleA)
	if !m.statusBad || len(m.cfg.Rules) != 2 {
		t.Errorf("outside change was not reloaded: %q", m.status)
	}
}

func TestUIActivityCreatesRule(t *testing.T) {
	m := newTestUI(t, ruleA)
	press(m, "2")
	press(m, "enter") // nothing to select yet
	m.Update(monitorEvent{URL: "https://docs.example.com/team/x", Browser: "chrome", Profile: "Default"})
	press(m, "enter", "left", "4", "enter")
	wantRules(t, ruleA, Rule{Match: "*.example.com", Browser: "edge"})
}

func TestUIActivityKeepsSelection(t *testing.T) {
	m := newTestUI(t)
	press(m, "2")
	for _, u := range []string{"https://1.com", "https://2.com"} {
		m.Update(monitorEvent{URL: u})
	}
	press(m, "down")
	m.Update(monitorEvent{URL: "https://3.com"})
	if got := m.events[m.cursor[tabActivity]].URL; got != "https://1.com" {
		t.Errorf("selected %s after a new link arrived", got)
	}
	for range maxEvents + 10 {
		m.Update(monitorEvent{URL: "https://n.com"})
	}
	if len(m.events) != maxEvents || m.cursor[tabActivity] >= maxEvents {
		t.Errorf("events = %d, cursor = %d", len(m.events), m.cursor[tabActivity])
	}
}

func TestUIRenderFitsScreen(t *testing.T) {
	var rules []Rule
	for range 60 {
		rules = append(rules, Rule{Match: strings.Repeat("long.", 30) + "com", Browser: "chrome", Profile: "Work"})
	}
	m := newTestUI(t, rules...)
	m.Update(monitorEvent{URL: "https://evil.com/\x1b]0;owned\x07" + strings.Repeat("x", 300), Browser: "chrome"})

	for _, size := range [][2]int{{80, 24}, {40, 10}, {200, 50}, {10, 4}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, keys := range [][]string{{"1"}, {"G"}, {"d"}, {"n", "a"}, {"regex:x"}, {"esc", "e"}, {"esc", "2"}, {"enter"}, {"right", "right"}, {"esc", "3"}, {"enter"}, {"esc", "1", "enter"}} {
			press(m, keys...)
			out := m.render()
			lines := strings.Split(out, "\n")
			if len(lines) > size[1] {
				t.Errorf("%v after %q: %d lines", size, keys, len(lines))
			}
			for _, line := range lines {
				if w := lipgloss.Width(line); w > size[0] {
					t.Errorf("%v after %q: line is %d wide: %q", size, keys, w, ansi.Strip(line))
				}
			}
			if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
				t.Errorf("%v after %q: escape code from a link reached the screen", size, keys)
			}
		}
		press(m, "esc")
	}
}

// Runs the real program loop, with a pipe for a keyboard and a buffer for a screen.
func TestUIProgram(t *testing.T) {
	m := newTestUI(t, ruleA)
	keys, keyboard := io.Pipe()
	defer keyboard.Close()
	var screen bytes.Buffer
	p := tea.NewProgram(m, tea.WithInput(keys), tea.WithOutput(&screen), tea.WithWindowSize(80, 24), tea.WithoutSignals())
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()

	p.Send(monitorEvent{URL: "https://live.example.com", Browser: "edge"})
	io.WriteString(keyboard, "2")
	time.Sleep(200 * time.Millisecond) // let a frame render
	io.WriteString(keyboard, "q")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		p.Kill()
		t.Fatal("did not quit")
	}
	if !strings.Contains(ansi.Strip(screen.String()), "live.example.com") {
		t.Errorf("link never reached the screen")
	}
}

func TestUIHelpFitsNormalTerminal(t *testing.T) {
	m := newTestUI(t, ruleA)
	for _, keys := range [][]string{{"1"}, {"e"}, {"e"}, {"esc", "a"}, {"https://x.com", "enter"}, {"esc", "d"}, {"n", "2"}, {"3"}, {"enter"}, {"esc", "4"}, {"down", "enter"}} {
		press(m, keys...)
		footer := m.footer()
		if help := footer[len(footer)-1]; lipgloss.Width(help) > 80 {
			t.Errorf("after %q: help is %d wide: %s", keys, lipgloss.Width(help), ansi.Strip(help))
		}
	}
}

func TestUIRedirectLinkUsesTheAddressInside(t *testing.T) {
	m := newTestUI(t, Rule{Match: "*.outlook.com", Browser: "firefox", Profile: "dev"})
	press(m, "2")
	m.Update(monitorEvent{URL: safeLink, Address: "https://github.com/myorg/repo?x=1", Browser: "firefox", Profile: "dev"})
	wantScreen(t, m, "↪ https://github.com/")
	press(m, "enter")
	wantScreen(t, m, "inside a redirect link from eur01.safelinks.protection.outlook.com", "https://github.com/myorg/repo",
		"Now   firefox / dev, because of rule #1 *.outlook.com")
	press(m, "right", "4")
	if strings.Contains(screen(m), "would still open") {
		t.Errorf("the new rule would not catch its own link:\n%s", screen(m))
	}
	press(m, "enter")
	wantRules(t, Rule{Match: "*.outlook.com", Browser: "firefox", Profile: "dev"}, Rule{Match: "github.com/myorg", Browser: "edge"})
	press(m, "1")
	paste(m, safeLink)
	wantScreen(t, m, "Now   edge, because of rule #2 github.com/myorg")
}

func TestUITogglesPrivate(t *testing.T) {
	m := newTestUI(t, Rule{Match: "a.com", Browser: "edge"})
	toggle := func() { m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}) }

	paste(m, "https://a.com/x") // only private changes, not the browser
	press(m, "p")
	wantScreen(t, m, "edge [private]")
	press(m, "enter")
	private := Rule{Match: "a.com", Browser: "edge", Private: true}
	wantRules(t, private)

	paste(m, "https://a.com/x") // a narrower rule starts out private too
	wantScreen(t, m, "Now   edge [private], because")
	press(m, "right", "enter")
	if m.panel == nil {
		t.Error("saved a rule that changes nothing")
	}
	press(m, "p", "enter")
	wantRules(t, Rule{Match: "a.com/x", Browser: "edge"}, private)

	press(m, "down", "e", "p", "enter") // off again
	private.Private = false
	wantRules(t, Rule{Match: "a.com/x", Browser: "edge"}, private)

	press(m, "a", "p.com") // p is typed here
	toggle()
	press(m, "enter")
	wantRules(t, Rule{Match: "a.com/x", Browser: "edge"}, private, Rule{Match: "p.com", Browser: "chrome", Private: true})

	m.openDefault(m.cfg.Default)
	press(m, "p")
	toggle()
	if m.panel.private != nil || strings.Contains(screen(m), "[private]") {
		t.Error("the default browser was made private")
	}
}

func TestUIPrivateCanBeTurnedOffForUnsupportedBrowser(t *testing.T) {
	m := newTestUI(t, Rule{Match: "a.com", Browser: "chrome", Private: true})
	m.cfg.Browsers["custom"] = BrowserDef{Windows: "x", Darwin: "x", Linux: "x"}
	m.cfg.Rules = append(m.cfg.Rules, Rule{Match: "b.com", Browser: "custom"}) // so it is offered
	if err := saveConfig(m.cfg); err != nil {
		t.Fatal(err)
	}
	m.setConfig(m.cfg)
	press(m, "e")
	m.panel.selectTarget(m, BrowserTarget{Browser: "custom"})
	wantScreen(t, m, "don't know how to open a private window")
	press(m, "p", "enter")
	wantRules(t, Rule{Match: "a.com", Browser: "custom"}, Rule{Match: "b.com", Browser: "custom"})
}

func TestUIKeepsRuleOptions(t *testing.T) {
	rule := Rule{Match: "a.com", Browser: "chrome", Profile: "Work", Private: true, Args: []string{"--app={url}"}}
	m := newTestUI(t, rule)
	wantScreen(t, m, "private --app={url}")
	press(m, "e")
	wantScreen(t, m, "chrome / Work [private --app={url}]")
	press(m, "4", "enter")
	rule.Browser, rule.Profile = "edge", ""
	wantRules(t, rule)

	paste(m, "https://a.com/x") // updates the same rule
	press(m, "1", "enter")
	rule.Browser, rule.Profile = "chrome", "Personal"
	wantRules(t, rule)

	press(m, "e", "5") // firefox can't do this
	wantScreen(t, m, "firefox can't combine private with {url}")
	press(m, "enter", "esc")
	wantRules(t, rule)

	paste(m, "https://b.com") // options don't leak into other rules
	press(m, "4", "enter")
	wantRules(t, rule, Rule{Match: "b.com", Browser: "edge"})
}

func TestUIAppRule(t *testing.T) {
	const meeting = "https://zoom.us/j/123?pwd=x"
	m := newTestUI(t, Rule{Match: "*.zoom.us", Browser: "edge"})
	setInstalledApps(t, "zoommtg")
	paste(m, meeting)
	wantScreen(t, m, "Now   edge, because", "6  zoom app")
	if strings.Contains(screen(m), "teams app") {
		t.Error("an app that isn't installed is offered")
	}
	press(m, "left", "6")
	wantScreen(t, m, "updates #1", "opens in edge")
	press(m, "enter")
	rule := Rule{Match: "*.zoom.us", App: "zoom", Browser: "edge"} // edge is kept for other links
	wantRules(t, rule)
	wantScreen(t, m, "zoom app", "else edge")

	paste(m, meeting)
	wantScreen(t, m, "Now   zoom app, because of rule #1 *.zoom.us")
	press(m, "esc")
	paste(m, "https://zoom.us/account")
	wantScreen(t, m, "Now   edge, because of rule #1 *.zoom.us")
	press(m, "6")
	wantScreen(t, m, "The zoom app can't open this link, so it opens in edge")
	press(m, "esc", "e")
	wantScreen(t, m, "Was   *.zoom.us → zoom app [else edge]")
	press(m, "5", "enter")
	wantRules(t, Rule{Match: "*.zoom.us", Browser: "firefox", Profile: "dev"})

	m.Update(monitorEvent{URL: meeting, App: "zoom", Rule: "*.zoom.us"})
	press(m, "2")
	wantScreen(t, m, "zoom app")
	m.openDefault(m.cfg.Default)
	if strings.Contains(screen(m), "zoom app") {
		t.Error("an app is offered as the default browser")
	}
}

func TestUIAppsOnBrowsersTab(t *testing.T) {
	broad := Rule{Match: "*.microsoft.com", Browser: "edge"}
	m := newTestUI(t, broad)
	setInstalledApps(t, "msteams")
	press(m, "3", "G")
	wantScreen(t, m, "Desktop apps", "teams         installed", "zoom          not installed", "Rules for Teams", "press enter")
	press(m, "enter")
	wantScreen(t, m, "teams.microsoft.com  goes in at #1, above *.microsoft.com", "▸ 6  teams app")
	press(m, "enter")
	rule := Rule{Match: "teams.microsoft.com", App: "teams", Browser: "edge"}
	wantRules(t, rule, broad)
	wantScreen(t, m, "#1  teams.microsoft.com")

	press(m, "enter") // now edits that rule
	wantScreen(t, m, "Edit rule #1")
	press(m, "esc", "up", "enter")
	if m.panel != nil || !m.statusBad {
		t.Error("a rule was started for an app that isn't installed")
	}

	setInstalledApps(t, "zoommtg")
	press(m, "enter")
	wantScreen(t, m, "Rule  *.zoom.us", "▸ 6  zoom app")
	press(m, "esc", "up")
	wantScreen(t, m, "Profiles in ")

	m.browsers = nil
	press(m, "g")
	wantScreen(t, m, "No browsers found.", "Rules for Zoom")
}

func TestUIReopensLinks(t *testing.T) {
	m := newTestUI(t)
	var opened []string
	var result error
	m.open = func(link string) error { opened = append(opened, link); return result }
	reopen := func() {
		if _, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Text: "o"}); cmd != nil {
			m.Update(cmd())
		}
	}

	press(m, "2")
	reopen() // nothing to open yet
	for _, link := range []string{"--not-a-link", "https://old.com/?utm_source=x", safeLink} {
		m.Update(monitorEvent{URL: link, Address: "https://inside.com", Browser: "edge"})
	}
	wantScreen(t, m, "o open again")
	reopen()
	wantScreen(t, m, "Opened again")
	press(m, "down")
	reopen()
	press(m, "down")
	reopen()
	wantScreen(t, m, "only web links can be opened again")
	if want := []string{safeLink, "https://old.com/?utm_source=x"}; !reflect.DeepEqual(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}

	result = errors.New("no browser could be started")
	press(m, "up")
	reopen()
	wantScreen(t, m, "no browser could be started")
	if !m.statusBad {
		t.Error("a failure is shown as a success")
	}
}
