//go:build !handler

package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"gopkg.in/yaml.v3"
)

type uiTab int

const (
	tabRules uiTab = iota
	tabActivity
	tabBrowsers
	tabCount
)

const maxEvents = 500

var (
	tabNames = [tabCount]string{"Rules", "Activity", "Browsers"}

	styleBold   = lipgloss.NewStyle().Bold(true)
	styleAccent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	styleTab    = lipgloss.NewStyle().Bold(true).Reverse(true)
	styleFaint  = lipgloss.NewStyle().Faint(true)
	styleGood   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleBad    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

type browserRow struct {
	name       string
	exe        string
	found      bool
	configured bool
}

type uiModel struct {
	cfg        *Config
	tab        uiTab
	cursor     [tabCount]int
	width      int
	height     int
	events     []monitorEvent // newest first
	monitorErr error
	browsers   []browserRow
	profiles   map[string][]BrowserProfile // cache, filled on first use

	form     *ruleForm
	tester   *textinput.Model
	deleting bool

	status    string
	statusBad bool
}

func runUI(tab uiTab) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	m := newUIModel(cfg)
	m.tab = tab

	// The listener needs the program and the program needs to know whether the
	// listener started, so events wait in a channel until the program runs.
	events := make(chan monitorEvent, 64)
	listener, err := listenForEvents(func(e monitorEvent) { events <- e })
	if err != nil {
		m.monitorErr = err
	} else {
		defer listener.Close()
	}

	p := tea.NewProgram(m)
	go func() {
		for e := range events {
			p.Send(e)
		}
	}()
	_, err = p.Run()
	return err
}

func newUIModel(cfg *Config) *uiModel {
	m := &uiModel{width: 80, height: 24, profiles: map[string][]BrowserProfile{}}
	m.setConfig(cfg)
	return m
}

func (m *uiModel) setConfig(cfg *Config) {
	m.cfg = cfg
	m.browsers = nil
	for _, name := range cfg.browserNames() {
		exe := browserExe(name, cfg.Browsers[name])
		m.browsers = append(m.browsers, browserRow{name, exe, exeExists(exe), true})
	}
	for _, kb := range installedBrowsers() {
		if _, ok := cfg.Browsers[kb.ConfigKey]; !ok {
			m.browsers = append(m.browsers, browserRow{kb.ConfigKey, kb.exe(), true, false})
		}
	}
	m.moveCursor(0)
}

func (m *uiModel) profilesOf(browser string) []BrowserProfile {
	if cached, ok := m.profiles[browser]; ok {
		return cached
	}
	var profiles []BrowserProfile
	if kb, ok := findKnownBrowser(browser); ok {
		profiles, _ = kb.profiles() // unreadable is shown the same as none
	}
	m.profiles[browser] = profiles
	return profiles
}

// ── update ────────────────────────────────────────────────────────────────────

func (m *uiModel) Init() tea.Cmd { return nil }

func (m *uiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case monitorEvent:
		m.addEvent(msg)
		return m, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.status = ""
		switch {
		case m.form != nil:
			return m, m.updateForm(msg)
		case m.tester != nil:
			return m, m.updateTester(msg)
		case m.deleting:
			m.deleting = false
			if msg.String() == "y" {
				m.deleteRule()
			}
			return m, nil
		}
		return m, m.updateList(msg.String())
	}

	// Pastes and cursor blinks
	if m.form != nil {
		return m, m.form.update(msg)
	}
	if m.tester != nil {
		return m, m.updateTester(msg)
	}
	return m, nil
}

func (m *uiModel) addEvent(e monitorEvent) {
	m.events = append([]monitorEvent{e}, m.events...)
	if len(m.events) > maxEvents {
		m.events = m.events[:maxEvents]
	}
	// Stay on the selected link, unless following the newest.
	if m.cursor[tabActivity] > 0 {
		m.cursor[tabActivity] = min(m.cursor[tabActivity]+1, len(m.events)-1)
	}
}

func (m *uiModel) updateList(key string) tea.Cmd {
	switch key {
	case "q":
		return tea.Quit
	case "tab", "right":
		m.tab = (m.tab + 1) % tabCount
	case "shift+tab", "left":
		m.tab = (m.tab + tabCount - 1) % tabCount
	case "1", "2", "3":
		m.tab = uiTab(key[0] - '1')
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "home", "g":
		m.moveCursor(-m.rowCount())
	case "end", "G":
		m.moveCursor(m.rowCount())
	default:
		switch m.tab {
		case tabRules:
			return m.updateRules(key)
		case tabActivity:
			if key == "enter" {
				return m.ruleFromEvent()
			}
		case tabBrowsers:
			if key == "enter" {
				return m.chooseBrowser()
			}
		}
	}
	return nil
}

func (m *uiModel) updateRules(key string) tea.Cmd {
	i := m.cursor[tabRules]
	onRule := i < len(m.cfg.Rules)
	switch key {
	case "a":
		return m.openForm(newRuleForm(formAdd, Rule{Browser: m.cfg.Default.Browser}, nil, m.cfg, m.profilesOf))
	case "e", "enter":
		if !onRule {
			return m.editDefault(m.cfg.Default)
		}
		f := newRuleForm(formEdit, m.cfg.Rules[i], nil, m.cfg, m.profilesOf)
		f.index = i
		return m.openForm(f)
	case "d", "delete":
		m.deleting = onRule
	case "J", "shift+down":
		m.moveRule(1)
	case "K", "shift+up":
		m.moveRule(-1)
	case "t":
		input := textinput.New()
		input.Prompt = ""
		input.Placeholder = "paste a link"
		input.SetWidth(max(m.width-12, 20))
		m.tester = &input
		return m.tester.Focus()
	}
	return nil
}

func (m *uiModel) openForm(f *ruleForm) tea.Cmd {
	m.form = f
	return f.moveFocus(0)
}

func (m *uiModel) editDefault(target BrowserTarget) tea.Cmd {
	rule := Rule{Browser: target.Browser, Profile: target.Profile}
	return m.openForm(newRuleForm(formDefault, rule, nil, m.cfg, m.profilesOf))
}

func (m *uiModel) ruleFromEvent() tea.Cmd {
	if len(m.events) == 0 {
		return nil
	}
	e := m.events[m.cursor[tabActivity]]
	suggestions := suggestionsFor(e.URL)
	if len(suggestions) == 0 {
		m.fail(errors.New("no rule can be created for this link"))
		return nil
	}
	return m.openForm(newRuleForm(formPrepend, Rule{Browser: e.Browser, Profile: e.Profile}, suggestions, m.cfg, m.profilesOf))
}

// chooseBrowser makes a configured browser the default, or adds a detected one.
func (m *uiModel) chooseBrowser() tea.Cmd {
	if len(m.browsers) == 0 {
		return nil
	}
	row := m.browsers[m.cursor[tabBrowsers]]
	if row.configured {
		target := BrowserTarget{Browser: row.name}
		if row.name == m.cfg.Default.Browser {
			target = m.cfg.Default
		}
		return m.editDefault(target)
	}
	m.change("Added "+row.name, func(cfg *Config) error {
		kb, _ := findKnownBrowser(row.name)
		cfg.Browsers[row.name] = kb.def()
		return nil
	})
	return nil
}

func (m *uiModel) updateForm(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.form = nil
		return nil
	case "enter":
		if m.change("Saved", m.form.apply) {
			if m.form.kind == formAdd {
				m.cursor[tabRules] = len(m.cfg.Rules) - 1
			}
			m.form = nil
		}
		return nil
	}
	return m.form.update(msg)
}

func (m *uiModel) updateTester(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok && (key.String() == "esc" || key.String() == "enter") {
		m.tester = nil
		return nil
	}
	input, cmd := m.tester.Update(msg)
	m.tester = &input
	return cmd
}

func (m *uiModel) deleteRule() {
	i := m.cursor[tabRules]
	m.change("Deleted "+m.cfg.Rules[i].Match, func(cfg *Config) error {
		cfg.Rules = append(cfg.Rules[:i], cfg.Rules[i+1:]...)
		return nil
	})
}

func (m *uiModel) moveRule(delta int) {
	from := m.cursor[tabRules]
	to := from + delta
	if from >= len(m.cfg.Rules) || to < 0 || to >= len(m.cfg.Rules) {
		return
	}
	if m.change("", func(cfg *Config) error {
		cfg.Rules[from], cfg.Rules[to] = cfg.Rules[to], cfg.Rules[from]
		return nil
	}) {
		m.cursor[tabRules] = to
	}
}

// change applies an edit to the config on disk. If the file no longer matches
// what is on screen, it reloads instead of overwriting someone else's edit.
func (m *uiModel) change(done string, apply func(*Config) error) bool {
	cfg, err := loadConfig()
	if err != nil {
		return m.fail(err)
	}
	if !sameConfig(cfg, m.cfg) {
		m.setConfig(cfg)
		if m.form != nil && m.form.kind == formEdit {
			m.form = nil // its rule may have moved
		}
		return m.fail(errors.New("the config was changed elsewhere and has been reloaded, so nothing was saved. Try again"))
	}
	if err := apply(cfg); err != nil {
		return m.fail(err)
	}
	if err := saveConfig(cfg); err != nil {
		return m.fail(err)
	}
	m.setConfig(cfg)
	m.status, m.statusBad = done, false
	return true
}

func sameConfig(a, b *Config) bool {
	x, errX := yaml.Marshal(a)
	y, errY := yaml.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

func (m *uiModel) fail(err error) bool {
	m.status, m.statusBad = err.Error(), true
	return false
}

func (m *uiModel) rowCount() int {
	switch m.tab {
	case tabRules:
		return len(m.cfg.Rules) + 1 // plus the default
	case tabActivity:
		return len(m.events)
	}
	return len(m.browsers)
}

func (m *uiModel) moveCursor(delta int) {
	m.cursor[m.tab] = max(0, min(m.cursor[m.tab]+delta, m.rowCount()-1))
}

// ── view ──────────────────────────────────────────────────────────────────────

func (m *uiModel) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "Browser Router"
	return v
}

func (m *uiModel) render() string {
	var tabs []string
	for i, name := range tabNames {
		name = fmt.Sprintf(" %d %s ", i+1, name)
		if uiTab(i) == m.tab {
			name = styleTab.Render(name)
		}
		tabs = append(tabs, name)
	}
	header := []string{strings.Join(tabs, " "), strings.Repeat("─", m.width)}
	footer := append([]string{strings.Repeat("─", m.width)}, m.footer()...)

	space := max(m.height-len(header)-len(footer), 1)
	var body []string
	if m.form != nil {
		body = m.form.view()
	} else {
		body = m.list(space)
	}
	if len(body) > space {
		body = body[:space]
	}
	for len(body) < space {
		body = append(body, "")
	}

	lines := append(append(header, body...), footer...)
	lines = lines[:min(len(lines), max(m.height, 1))]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, m.width, "…")
	}
	return strings.Join(lines, "\n")
}

func (m *uiModel) footer() []string {
	status := styleGood.Render(m.status)
	if m.statusBad {
		status = styleBad.Render(m.status)
	}

	var help string
	switch {
	case m.form != nil:
		help = "↑/↓ field   ←/→ choose   enter save   esc cancel"
	case m.tester != nil:
		status = m.testResult()
		return []string{"Test link: " + m.tester.View(), status, styleFaint.Render("esc close")}
	case m.deleting:
		status = styleBad.Render(fmt.Sprintf("Delete rule #%d %s?", m.cursor[tabRules]+1, printable(m.cfg.Rules[m.cursor[tabRules]].Match)))
		help = "y delete   any other key cancel"
	case m.tab == tabRules:
		help = "a add   e edit   d delete   J/K move   t test link   tab next   q quit"
	case m.tab == tabActivity:
		help = "enter create rule   tab next   q quit"
	default:
		help = "enter set default or add   tab next   q quit"
	}
	return []string{status, styleFaint.Render(help)}
}

// tested returns the row the tested link matches, or -1.
func (m *uiModel) tested() (row int, target BrowserTarget) {
	if m.tester == nil || strings.TrimSpace(m.tester.Value()) == "" {
		return -1, BrowserTarget{}
	}
	link := strings.TrimSpace(m.tester.Value())
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	target, match := route(link, m.cfg)
	for i, r := range m.cfg.Rules {
		if match != "" && r.Match == match {
			return i, target
		}
	}
	return len(m.cfg.Rules), target
}

func (m *uiModel) testResult() string {
	row, target := m.tested()
	switch {
	case row < 0:
		return ""
	case row == len(m.cfg.Rules):
		return styleGood.Render("No rule matches, so it opens in the default: " + targetLabel(target))
	}
	return styleGood.Render(fmt.Sprintf("Rule #%d opens it in %s", row+1, targetLabel(target)))
}

func targetLabel(t BrowserTarget) string {
	if t.Profile == "" {
		return printable(t.Browser)
	}
	return printable(t.Browser + " / " + t.Profile)
}

// list renders the rows of the current tab that fit, keeping the cursor visible.
func (m *uiModel) list(space int) []string {
	var head, rows, tail []string
	marked := m.cursor[m.tab]
	switch m.tab {
	case tabRules:
		rows = m.ruleRows()
		if row, _ := m.tested(); row >= 0 {
			marked = row
		}
	case tabActivity:
		if m.monitorErr != nil {
			return []string{styleBad.Render("Can't watch links. Is another ui or monitor running?"), styleFaint.Render(m.monitorErr.Error())}
		}
		if len(m.events) == 0 {
			return []string{styleFaint.Render("Waiting for links. Open one anywhere to see it here.")}
		}
		rows = m.eventRows()
	case tabBrowsers:
		if len(m.browsers) == 0 {
			return []string{styleFaint.Render("No browsers found.")}
		}
		rows, tail = m.browserRows(), m.profileLines()
	}

	visible := max(space-len(head)-len(tail), 1)
	start := max(0, min(marked-visible/2, len(rows)-visible))
	out := head
	for i := start; i < min(start+visible, len(rows)); i++ {
		if i == marked {
			out = append(out, styleAccent.Render("▸ "+rows[i]))
		} else {
			out = append(out, "  "+rows[i])
		}
	}
	return append(out, tail...)
}

func (m *uiModel) ruleRows() []string {
	width := max(min(m.width-40, 50), 20)
	var rows []string
	for i, r := range m.cfg.Rules {
		rows = append(rows, fmt.Sprintf("%3d  %s  %s  %s", i+1, pad(r.Match, width), pad(r.Browser, 10), printable(r.Profile)))
	}
	return append(rows, fmt.Sprintf("     %s  %s  %s", pad("(everything else)", width), pad(m.cfg.Default.Browser, 10), printable(m.cfg.Default.Profile)))
}

func (m *uiModel) eventRows() []string {
	width := max(m.width-56, 20)
	var rows []string
	for _, e := range m.events {
		rule := "default"
		if e.Rule != "" {
			rule = e.Rule
		}
		target := targetLabel(BrowserTarget{Browser: e.Browser, Profile: e.Profile})
		rows = append(rows, fmt.Sprintf("%s  %s  %s  %s", e.Time.Local().Format("15:04:05"), pad(e.URL, width), pad(target, 20), printable(rule)))
	}
	return rows
}

func (m *uiModel) browserRows() []string {
	var rows []string
	for _, b := range m.browsers {
		note := ""
		switch {
		case !b.configured:
			note = "not added"
		case b.name == m.cfg.Default.Browser:
			note = "default"
		}
		exe := printable(b.exe)
		if !b.found {
			exe = "not installed"
		}
		rows = append(rows, fmt.Sprintf("%s  %s  %s", pad(b.name, 12), pad(note, 10), exe))
	}
	return rows
}

func (m *uiModel) profileLines() []string {
	b := m.browsers[m.cursor[tabBrowsers]]
	lines := []string{"", styleBold.Render("Profiles in " + printable(b.name))}
	profiles := m.profilesOf(b.name)
	if len(profiles) == 0 {
		return append(lines, styleFaint.Render("  none found"))
	}
	for _, p := range profiles {
		lines = append(lines, "  "+pad(p.DisplayName, 24)+"  "+styleFaint.Render(printable(p.DirName)))
	}
	return lines
}

// printable drops control characters, so a link can't send escape codes to the terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}

// pad fits text to exactly width columns.
func pad(s string, width int) string {
	s = ansi.Truncate(printable(s), width, "…")
	return s + strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
}
