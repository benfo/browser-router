//go:build !handler

package main

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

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
	tabSettings
	tabCount
)

const maxEvents = 500

var (
	tabNames = [tabCount]string{"Rules", "Activity", "Browsers", "Settings"}

	styleBold   = lipgloss.NewStyle().Bold(true)
	styleAccent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	styleTab    = lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(lipgloss.Color("6"))
	styleFaint  = lipgloss.NewStyle().Faint(true)
	styleGood   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleBad    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))

	styleRemoved = styleBad.Strikethrough(true)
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
	open       func(link string) error     // replaced in tests

	panel    *rulePanel
	setting  *settingEdit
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
	m := &uiModel{width: 80, height: 24, profiles: map[string][]BrowserProfile{}, open: openURL}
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
	m.cursor[tabBrowsers] = min(m.cursor[tabBrowsers], len(m.browsers)+len(desktopApps)-1)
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
	case reopenedMsg:
		if msg.err != nil {
			m.fail(msg.err)
		} else {
			m.status, m.statusBad = "Opened again", false
		}
		return m, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.status = ""
		switch {
		case m.panel != nil:
			return m, m.updatePanel(msg)
		case m.setting != nil:
			return m, m.updateSettingEdit(msg)
		case m.deleting:
			m.deleting = false
			if msg.String() == "y" && m.tab == tabSettings {
				m.deleteSetting()
			} else if msg.String() == "y" {
				m.deleteRule()
			}
			return m, nil
		}
		return m, m.updateList(msg.String())
	}

	// Pastes and cursor blinks
	if m.panel != nil {
		return m, m.updatePanel(msg)
	}
	if m.setting != nil {
		return m, m.updateSettingEdit(msg)
	}
	if paste, ok := msg.(tea.PasteMsg); ok && m.tab == tabRules && !m.deleting {
		return m, m.openPanel(paste.Content)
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
	case "1", "2", "3", "4":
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
			switch key {
			case "enter":
				return m.ruleFromEvent()
			case "o":
				return m.reopen()
			}
		case tabBrowsers:
			if key == "enter" {
				return m.chooseBrowser()
			}
		case tabSettings:
			return m.updateSettings(key)
		}
	}
	return nil
}

func (m *uiModel) updateRules(key string) tea.Cmd {
	i := m.cursor[tabRules]
	onRule := i < len(m.cfg.Rules)
	switch key {
	case "a":
		return m.openPanel("")
	case "e", "enter":
		if !onRule {
			m.openDefault(m.cfg.Default)
			return nil
		}
		return m.openEdit(i)
	case "d", "delete":
		m.deleting = onRule
	case "J", "shift+down":
		m.moveRule(1)
	case "K", "shift+up":
		m.moveRule(-1)
	}
	return nil
}

func (m *uiModel) ruleFromEvent() tea.Cmd {
	if len(m.events) == 0 {
		return nil
	}
	e := m.events[m.cursor[tabActivity]]
	if !isWebLink(e.URL) {
		m.fail(errors.New("no rule can be created for this link"))
		return nil
	}
	return m.openPanel(e.URL)
}

type reopenedMsg struct{ err error }

// reopen opens the selected link again with the rules as they are now. It then
// shows up as a new event, like any other link. Only web links are opened, as
// events can come from any program on this computer.
func (m *uiModel) reopen() tea.Cmd {
	if len(m.events) == 0 {
		return nil
	}
	link := m.events[m.cursor[tabActivity]].URL
	if !isWebLink(link) {
		m.fail(errors.New("only web links can be opened again"))
		return nil
	}
	return func() tea.Msg { return reopenedMsg{m.open(link)} }
}

// chooseBrowser makes a configured browser the default, or adds a detected one.
func (m *uiModel) chooseBrowser() tea.Cmd {
	if app, ok := m.selectedApp(); ok {
		return m.openApp(app)
	}
	row := m.browsers[m.cursor[tabBrowsers]]
	if row.configured {
		m.openDefault(m.cfg.Default)
		if row.name != m.cfg.Default.Browser {
			i := slices.IndexFunc(m.panel.targets, func(t BrowserTarget) bool { return t.Browser == row.name })
			if i < 0 {
				m.panel = nil
				m.fail(fmt.Errorf("%s is not installed", row.name))
				return nil
			}
			m.panel.target = i
		}
		return nil
	}
	m.change("Added "+row.name, func(cfg *Config) error {
		kb, _ := findKnownBrowser(row.name)
		cfg.Browsers[row.name] = kb.def()
		return nil
	})
	return nil
}

// selectedApp returns the app under the cursor on the Browsers tab, where the
// apps come after the browsers.
func (m *uiModel) selectedApp() (desktopApp, bool) {
	i := m.cursor[tabBrowsers] - len(m.browsers)
	if i < 0 {
		return desktopApp{}, false
	}
	return desktopApps[i], true
}

// appRule returns the index of the first rule that uses the app, or -1.
func (m *uiModel) appRule(app desktopApp) int {
	return slices.IndexFunc(m.cfg.Rules, func(r Rule) bool { return r.App == app.Name })
}

// openApp edits the app's rule, or starts one with its usual pattern.
func (m *uiModel) openApp(app desktopApp) tea.Cmd {
	if i := m.appRule(app); i >= 0 {
		return m.openEdit(i)
	}
	if err := app.problem(); err != nil {
		m.fail(err)
		return nil
	}
	cmd := m.openPanel(app.Example)
	p := m.panel
	p.selectTarget(m, BrowserTarget{App: app.Name})
	p.stop = max(0, slices.IndexFunc(p.stops, func(s linkStop) bool { return s.pattern == app.Pattern }))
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
		if m.panel != nil && m.panel.edit >= 0 {
			m.panel = nil // its rule may have moved
		}
		if m.setting != nil && m.setting.row.index >= 0 {
			m.setting = nil // likewise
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
	case tabSettings:
		return len(m.settings())
	}
	return len(m.browsers) + len(desktopApps)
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
	if m.panel != nil {
		body = m.panelView(space)
	} else if m.setting != nil {
		body = m.settingEditView()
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
	case m.panel != nil:
		help = m.panelHelp()
	case m.setting != nil:
		help = "enter save   esc cancel"
	case m.deleting && m.tab == tabSettings:
		status = styleBad.Render("Delete " + printable(m.selectedSetting().value) + "?")
		help = "y delete   any other key cancel"
	case m.deleting:
		status = styleBad.Render(fmt.Sprintf("Delete rule #%d %s?", m.cursor[tabRules]+1, printable(m.cfg.Rules[m.cursor[tabRules]].Match)))
		help = "y delete   any other key cancel"
	case m.tab == tabRules:
		help = "a or paste link: check/add   e edit   d delete   J/K move   tab next   q quit"
	case m.tab == tabActivity:
		help = "enter create rule   o open again   tab next   q quit"
	case m.tab == tabSettings:
		help = "enter switch, edit or add   d delete   tab next   q quit"
	default:
		help = "enter set default, add or make app rule   tab next   q quit"
	}
	return []string{status, styleFaint.Render(help)}
}

// list renders the rows of the current tab that fit, keeping the cursor visible.
func (m *uiModel) list(space int) []string {
	var head, rows, tail []string
	marked := m.cursor[m.tab]
	section := -1 // row that the heading for apps goes above
	switch m.tab {
	case tabRules:
		rows = m.ruleRows()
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
			head = []string{styleFaint.Render("No browsers found.")}
		}
		rows, section = append(m.browserRows(), appRows()...), len(m.browsers)
		if app, ok := m.selectedApp(); ok {
			tail = m.appLines(app)
		} else {
			tail = m.profileLines()
		}
	case tabSettings:
		rows, tail = m.settingRows(), m.settingExample()
	}

	heading := []string{"", styleBold.Render("Desktop apps")}
	visible := space - len(head) - len(tail)
	if section >= 0 {
		visible -= len(heading)
	}
	visible = max(visible, 1)
	start := max(0, min(marked-visible/2, len(rows)-visible))
	out := head
	for i := start; i < min(start+visible, len(rows)); i++ {
		if i == section {
			out = append(out, heading...)
		}
		if i == marked {
			out = append(out, styleAccent.Render("▸ "+ansi.Strip(rows[i])))
		} else {
			out = append(out, "  "+rows[i])
		}
	}
	return append(out, tail...)
}

func (m *uiModel) ruleRows() []string {
	width := max(min(m.width-54, 50), 20)
	var rows []string
	for i, r := range m.cfg.Rules {
		row := fmt.Sprintf("%3d  %s  %s", i+1, pad(r.Match, width), pad(m.label(r.target()), 22))
		if by := blockedBy(m.cfg.Rules, i); by >= 0 {
			row += fmt.Sprintf("  never runs: see #%d", by+1)
		}
		if details := r.details(); details != "" {
			row += "  " + printable(details)
		}
		rows = append(rows, row)
	}
	return append(rows, fmt.Sprintf("     %s  %s", pad("(everything else)", width), m.label(m.cfg.Default)))
}

func (m *uiModel) eventRows() []string {
	width := max(m.width-56, 20)
	var rows []string
	for _, e := range m.events {
		rule := "default"
		if e.Rule != "" {
			rule = e.Rule
		}
		link := e.URL
		if e.Address != "" {
			link = "↪ " + e.Address
		}
		target := m.label(BrowserTarget{App: e.App, Browser: e.Browser, Profile: e.Profile})
		rows = append(rows, fmt.Sprintf("%s  %s  %s  %s", e.Time.Local().Format("15:04:05"), pad(link, width), pad(target, 20), printable(rule)))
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

func appRows() []string {
	var rows []string
	for _, app := range desktopApps {
		state := "installed"
		if err := checkScheme(app.Scheme); err != nil {
			state = err.Error()
		}
		rows = append(rows, pad(app.Name, 12)+"  "+state)
	}
	return rows
}

func (m *uiModel) appLines(app desktopApp) []string {
	lines := []string{"", styleBold.Render("Rules for " + app.Label)}
	for i, r := range m.cfg.Rules {
		if r.App == app.Name {
			lines = append(lines, fmt.Sprintf("  #%d  %s", i+1, printable(r.Match)))
		}
	}
	if len(lines) > 2 {
		return lines
	}
	if app.problem() != nil {
		return append(lines, styleFaint.Render("  none"))
	}
	return append(lines, styleFaint.Render("  none, press enter to open meeting links in the app"))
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

func textWidth(s string) int { return lipgloss.Width(printable(s)) }
