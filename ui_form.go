//go:build !handler

package main

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

type formKind int

const (
	formAdd     formKind = iota // append a rule
	formPrepend                 // add a rule ahead of the others
	formEdit                    // change the rule at index
	formDefault                 // change the default browser
)

type formField int

const (
	fieldSuggestion formField = iota
	fieldPattern
	fieldBrowser
	fieldProfile
)

type option struct{ value, label string }

type picker struct {
	options []option
	index   int
}

func (p *picker) move(delta int) {
	if n := len(p.options); n > 0 {
		p.index = (p.index + delta + n) % n
	}
}

func (p picker) selected() option {
	if len(p.options) == 0 {
		return option{}
	}
	return p.options[p.index]
}

type ruleForm struct {
	kind        formKind
	index       int
	description string
	fields      []formField
	focus       int

	suggestions picker
	pattern     textinput.Model
	browser     picker
	profile     picker
	profilesOf  func(browser string) []BrowserProfile
}

func newRuleForm(kind formKind, rule Rule, suggestions []string, cfg *Config, profilesOf func(string) []BrowserProfile) *ruleForm {
	f := &ruleForm{kind: kind, description: rule.Description, profilesOf: profilesOf}

	if len(suggestions) > 0 {
		f.fields = append(f.fields, fieldSuggestion)
		for _, s := range suggestions {
			f.suggestions.options = append(f.suggestions.options, option{s, s})
		}
		rule.Match = suggestions[0]
	}
	if kind != formDefault {
		f.fields = append(f.fields, fieldPattern)
	}
	f.fields = append(f.fields, fieldBrowser, fieldProfile)

	f.pattern = textinput.New()
	f.pattern.Prompt = ""
	f.pattern.Placeholder = "example.com, *.example.com, example.com/path or regex:..."
	f.pattern.SetWidth(60)
	f.pattern.SetValue(rule.Match)

	names := cfg.browserNames()
	if rule.Browser != "" && !slices.Contains(names, rule.Browser) {
		names = append(names, rule.Browser)
	}
	for i, name := range names {
		f.browser.options = append(f.browser.options, option{name, name})
		if name == rule.Browser {
			f.browser.index = i
		}
	}
	f.loadProfiles(rule.Profile)
	return f
}

// loadProfiles fills the profile picker for the chosen browser. A profile that
// is already configured keeps its exact spelling, even if it isn't found here.
func (f *ruleForm) loadProfiles(current string) {
	f.profile = picker{options: []option{{"", "(none)"}}}
	browser := f.browser.selected().value
	kb, _ := findKnownBrowser(browser)
	profiles := f.profilesOf(browser)
	configured, found := kb.findProfile(current, profiles)

	for _, p := range profiles {
		// Prefer the display name, unless it would resolve to another profile.
		value := p.DisplayName
		if match, ok := kb.findProfile(value, profiles); !ok || match != p {
			value = p.DirName
		}
		if current != "" && found && p == configured {
			value = current
			f.profile.index = len(f.profile.options)
		}
		label := p.DisplayName
		if p.DirName != p.DisplayName {
			label += " (" + p.DirName + ")"
		}
		f.profile.options = append(f.profile.options, option{value, label})
	}
	if current != "" && !found {
		f.profile.index = len(f.profile.options)
		f.profile.options = append(f.profile.options, option{current, current + " (not found on this machine)"})
	}
}

func (f *ruleForm) focused() formField { return f.fields[f.focus] }

func (f *ruleForm) moveFocus(delta int) tea.Cmd {
	f.focus = (f.focus + delta + len(f.fields)) % len(f.fields)
	if f.focused() == fieldPattern {
		return f.pattern.Focus()
	}
	f.pattern.Blur()
	return nil
}

// update handles everything except enter and esc, which belong to the UI.
func (f *ruleForm) update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "tab", "down":
			return f.moveFocus(1)
		case "shift+tab", "up":
			return f.moveFocus(-1)
		case "left", "right":
			if f.focused() != fieldPattern {
				delta := 1
				if key.String() == "left" {
					delta = -1
				}
				f.pick(delta)
				return nil
			}
		}
	}
	var cmd tea.Cmd
	f.pattern, cmd = f.pattern.Update(msg)
	return cmd
}

func (f *ruleForm) pick(delta int) {
	switch f.focused() {
	case fieldSuggestion:
		f.suggestions.move(delta)
		f.pattern.SetValue(f.suggestions.selected().value)
	case fieldBrowser:
		f.browser.move(delta)
		f.loadProfiles("")
	case fieldProfile:
		f.profile.move(delta)
	}
}

func (f *ruleForm) rule() Rule {
	return Rule{
		Description: f.description,
		Match:       strings.TrimSpace(f.pattern.Value()),
		Browser:     f.browser.selected().value,
		Profile:     f.profile.selected().value,
	}
}

// apply validates the form and writes it into cfg.
func (f *ruleForm) apply(cfg *Config) error {
	rule := f.rule()
	if f.kind == formDefault {
		if err := validateBrowser(rule.Browser, cfg); err != nil {
			return err
		}
		cfg.Default = BrowserTarget{Browser: rule.Browser, Profile: rule.Profile}
		return nil
	}

	if err := validateRule(rule, cfg); err != nil {
		return err
	}
	for i, r := range cfg.Rules {
		if r.Match == rule.Match && !(f.kind == formEdit && i == f.index) {
			return fmt.Errorf("rule #%d already uses this pattern, so edit that one instead", i+1)
		}
	}
	switch f.kind {
	case formAdd:
		cfg.Rules = append(cfg.Rules, rule)
	case formPrepend:
		cfg.Rules = append([]Rule{rule}, cfg.Rules...)
	case formEdit:
		cfg.Rules[f.index] = rule
	}
	return nil
}

func (f *ruleForm) title() string {
	switch f.kind {
	case formEdit:
		return fmt.Sprintf("Edit rule #%d", f.index+1)
	case formDefault:
		return "Default browser, used when no rule matches"
	case formPrepend:
		return "New rule, checked before the others"
	}
	return "New rule, checked after the others"
}

func (f *ruleForm) view() []string {
	lines := []string{styleBold.Render(f.title()), ""}
	for i, field := range f.fields {
		var label, value string
		switch field {
		case fieldSuggestion:
			label, value = "Suggestion", f.suggestions.selected().label
		case fieldPattern:
			label, value = "Pattern", f.pattern.View()
		case fieldBrowser:
			label, value = "Browser", f.browser.selected().label
		case fieldProfile:
			label, value = "Profile", f.profile.selected().label
		}
		focused := i == f.focus
		if field != fieldPattern {
			value = printable(value)
			if focused {
				value = "◂ " + value + " ▸"
			}
		}
		marker := "  "
		if focused {
			marker = "▸ "
			label = styleAccent.Render(pad(label, 12))
		} else {
			label = pad(label, 12)
		}
		lines = append(lines, marker+label+value)
	}
	return lines
}

// suggestionsFor returns rule patterns for an opened URL.
func suggestionsFor(rawURL string) []string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	return suggestPatterns(u)
}
