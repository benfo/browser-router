//go:build !handler

package main

import (
	"bytes"
	"io"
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
		if got[i] != want[i] {
			t.Errorf("rule %d = %+v, want %+v", i+1, got[i], want[i])
		}
	}
}

var (
	ruleA = Rule{Match: "a.com", Browser: "chrome", Profile: "Profile 1", Description: "keep me"}
	ruleB = Rule{Match: "b.com", Browser: "edge"}
)

func TestUIAddRule(t *testing.T) {
	m := newTestUI(t, ruleA)
	press(m, "a", "q.com/jk", "down", "down", "right", "right", "enter")
	if m.form != nil {
		t.Fatalf("form still open: %s", m.status)
	}
	// q, j and k are typed, not treated as shortcuts
	wantRules(t, ruleA, Rule{Match: "q.com/jk", Browser: "chrome", Profile: "Work"})
	if m.cursor[tabRules] != 1 {
		t.Errorf("cursor = %d, want the new rule", m.cursor[tabRules])
	}
}

func TestUIRejectsInvalidRule(t *testing.T) {
	m := newTestUI(t, ruleA)
	for _, pattern := range []string{"", "regex:[bad", "a.com"} {
		press(m, "a", pattern, "enter")
		if m.form == nil || !m.statusBad {
			t.Errorf("%q was accepted", pattern)
		}
		press(m, "esc")
	}
	wantRules(t, ruleA)
}

func TestUIEditKeepsOtherFields(t *testing.T) {
	m := newTestUI(t, ruleA, ruleB)
	press(m, "e", "enter")
	wantRules(t, ruleA, ruleB) // unchanged, including the profile's spelling

	press(m, "e", "x", "enter")
	edited := ruleA
	edited.Match = "a.comx"
	wantRules(t, edited, ruleB)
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
	press(m, "enter", "right", "right", "down", "right", "enter")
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
	press(m, "enter", "right", "enter") // second suggestion
	wantRules(t, Rule{Match: "*.example.com", Browser: "chrome", Profile: "Default"}, ruleA)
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

func TestUITestLink(t *testing.T) {
	m := newTestUI(t, ruleA, ruleB)
	press(m, "t", "b.com/x")
	if row, _ := m.tested(); row != 1 {
		t.Errorf("matched row %d, want 1", row)
	}
	press(m, "y")
	if !strings.Contains(m.render(), "Rule #2 opens it in edge") {
		t.Error("result is not shown")
	}
	press(m, "esc", "t", "https://other.com")
	if row, _ := m.tested(); row != 2 {
		t.Errorf("matched row %d, want the default", row)
	}
	wantRules(t, ruleA, ruleB)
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
		for _, keys := range [][]string{{"1"}, {"G"}, {"d"}, {"n", "a"}, {"esc", "t"}, {"esc", "2"}, {"enter"}, {"esc", "3"}} {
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
