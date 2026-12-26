//go:build !handler

package main

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type panelMode int

const (
	modeText    panelMode = iota // typing a pattern, or a link not yet confirmed
	modeLink                     // sliding along a link
	modeDefault                  // choosing the default browser
)

// rulePanel is the screen for checking a link and adding or changing a rule.
type rulePanel struct {
	mode  panelMode
	edit  int  // index of the rule being edited, or -1
	rule  Rule // the rule as it was, when editing
	input textinput.Model

	given *url.URL // set once a link is given; kept when switching to text
	link  *url.URL // the given link, or the address inside it if it's a redirect link
	shown *url.URL // what to slide along: the link, or one made from a saved pattern
	stops []linkStop
	stop  int

	targets []BrowserTarget
	target  int
	private *bool // set once the user chooses; until then see newRule
}

func (m *uiModel) newPanel(mode panelMode, selected BrowserTarget) *rulePanel {
	p := &rulePanel{mode: mode, edit: -1, targets: m.targets(selected)}
	if mode != modeDefault {
		p.targets = append(p.targets, m.appTargets()...)
	}
	p.selectTarget(m, selected)
	p.input = textinput.New()
	p.input.Prompt = ""
	p.input.Placeholder = "paste a link, or type a pattern like *.example.com"
	p.input.SetWidth(max(m.width-6, 20))
	return p
}

// openPanel starts a new rule. A link is ready to slide straight away.
func (m *uiModel) openPanel(text string) tea.Cmd {
	m.panel = m.newPanel(modeText, m.cfg.Default)
	m.panel.input.SetValue(strings.TrimSpace(text))
	cmd := m.panel.input.Focus()
	m.useLink()
	return cmd
}

func (m *uiModel) openEdit(index int) tea.Cmd {
	rule := m.cfg.Rules[index]
	m.panel = m.newPanel(modeText, rule.target())
	m.panel.edit, m.panel.rule = index, rule
	m.panel.input.SetValue(rule.Match)
	if u, stops, start := patternStops(rule.Match); u != nil {
		m.panel.mode, m.panel.shown, m.panel.stops, m.panel.stop = modeLink, u, stops, start
		return nil
	}
	return m.panel.input.Focus()
}

func (m *uiModel) openDefault(selected BrowserTarget) {
	m.panel = m.newPanel(modeDefault, selected)
}

// useLink switches to sliding if the text is a web link.
func (m *uiModel) useLink() bool {
	p := m.panel
	given, err := parseLink(p.input.Value())
	if err != nil {
		return false
	}
	u := innerAddress(given)
	stops, start := linkStops(u)
	if len(stops) == 0 {
		return false
	}
	p.mode, p.given, p.link, p.shown, p.stops, p.stop = modeLink, given, u, u, stops, start
	p.input.Blur()
	if p.edit < 0 {
		p.selectTarget(m, m.nowTarget(given))
	} else if i := slices.IndexFunc(stops, func(s linkStop) bool { return samePattern(s.pattern, p.rule.Match) }); i >= 0 {
		p.stop = i // start from the rule as it is
	}
	return true
}

// ── targets ───────────────────────────────────────────────────────────────────

// targets lists every browser and profile. A browser without a profile is only
// listed if it has none, or if the config already uses it that way.
func (m *uiModel) targets(extra BrowserTarget) []BrowserTarget {
	used := []BrowserTarget{extra, m.cfg.Default}
	for _, r := range m.cfg.Rules {
		used = append(used, BrowserTarget{Browser: r.Browser, Profile: r.Profile})
	}

	var out []BrowserTarget
	addUsed := func(browser string) {
		for _, t := range used {
			if t.Browser == browser && !slices.ContainsFunc(out, func(o BrowserTarget) bool { return m.sameTarget(o, t) }) {
				out = append(out, t)
			}
		}
	}
	for _, b := range m.browsers {
		if !b.configured {
			continue
		}
		if b.found {
			profiles := m.profilesOf(b.name)
			for _, p := range profiles {
				out = append(out, BrowserTarget{Browser: b.name, Profile: profileValue(b.name, p, profiles)})
			}
			if len(profiles) == 0 {
				out = append(out, BrowserTarget{Browser: b.name})
			}
		}
		addUsed(b.name)
	}
	return out
}

// appTargets lists the apps that are installed or already used by a rule.
func (m *uiModel) appTargets() []BrowserTarget {
	var out []BrowserTarget
	for _, app := range desktopApps {
		used := slices.ContainsFunc(m.cfg.Rules, func(r Rule) bool { return r.App == app.Name })
		if used || app.problem() == nil {
			out = append(out, BrowserTarget{App: app.Name})
		}
	}
	return out
}

// profileValue is how a profile is written to the config: its display name,
// unless that would resolve to a different profile.
func profileValue(browser string, p BrowserProfile, profiles []BrowserProfile) string {
	kb, _ := findKnownBrowser(browser)
	if match, ok := kb.findProfile(p.DisplayName, profiles); ok && match == p {
		return p.DisplayName
	}
	return p.DirName
}

func (m *uiModel) findProfile(t BrowserTarget) (BrowserProfile, bool) {
	kb, ok := findKnownBrowser(t.Browser)
	if !ok || t.Profile == "" {
		return BrowserProfile{}, false
	}
	return kb.findProfile(t.Profile, m.profilesOf(t.Browser))
}

// sameTarget treats a profile's folder and display names as the same profile.
func (m *uiModel) sameTarget(a, b BrowserTarget) bool {
	if a == b {
		return true
	}
	p, okP := m.findProfile(a)
	q, okQ := m.findProfile(b)
	return a.Browser == b.Browser && okP && okQ && p == q
}

// ruleLabel is label for a rule's target, with its options.
func (m *uiModel) ruleLabel(r Rule) string {
	label := m.label(r.target())
	if details := r.details(); details != "" {
		label += " [" + printable(details) + "]"
	}
	return label
}

// label names a target the way the browser does.
func (m *uiModel) label(t BrowserTarget) string {
	if t.App != "" {
		return printable(t.text())
	}
	name := t.Profile
	if p, ok := m.findProfile(t); ok && p.DisplayName != "" {
		name = p.DisplayName
	}
	if name == "" {
		return printable(t.Browser)
	}
	return printable(t.Browser + " / " + name)
}

func (p *rulePanel) selectTarget(m *uiModel, t BrowserTarget) {
	p.target = max(0, slices.IndexFunc(p.targets, func(o BrowserTarget) bool { return m.sameTarget(o, t) }))
}

func (p *rulePanel) selected() BrowserTarget {
	if len(p.targets) == 0 {
		return BrowserTarget{}
	}
	return p.targets[p.target]
}

func (m *uiModel) nowTarget(u *url.URL) BrowserTarget {
	target, _ := route(u.String(), m.cfg)
	return target
}

// nowRule is the rule that applies to the panel's link now, or nil.
func (m *uiModel) nowRule() *Rule {
	if m.panel.given == nil {
		return nil
	}
	i := matchIndex(m.panel.given.String(), m.cfg)
	if i < 0 {
		return nil
	}
	return &m.cfg.Rules[i]
}

// nowPrivate reports whether the panel's link opens in a private window now.
func (m *uiModel) nowPrivate() bool {
	rule := m.nowRule()
	return rule != nil && rule.Private
}

// ── update ────────────────────────────────────────────────────────────────────

func (m *uiModel) updatePanel(msg tea.Msg) tea.Cmd {
	p := m.panel
	if key, ok := msg.(tea.KeyPressMsg); ok {
		name := key.String()
		switch name {
		case "esc":
			m.panel = nil
			return nil
		case "enter":
			if p.mode != modeText || !m.useLink() {
				m.savePanel()
			}
			return nil
		case "ctrl+p":
			m.togglePrivate()
			return nil
		case "up":
			p.target = max(p.target-1, 0)
			return nil
		case "down":
			p.target = max(min(p.target+1, len(p.targets)-1), 0)
			return nil
		}
		if p.mode != modeText {
			if len(name) == 1 && name[0] >= '1' && name[0] <= '9' && int(name[0]-'1') < len(p.targets) {
				p.target = int(name[0] - '1')
			}
			if p.mode == modeLink {
				switch name {
				case "left":
					p.stop = max(p.stop-1, 0)
				case "right":
					p.stop = min(p.stop+1, len(p.stops)-1)
				case "p":
					m.togglePrivate()
				case "e":
					p.mode = modeText
					p.input.SetValue(p.stops[p.stop].pattern)
					p.input.CursorEnd()
					return p.input.Focus()
				}
			}
			return nil
		}
	}

	if paste, ok := msg.(tea.PasteMsg); ok && p.mode != modeDefault {
		// A pasted link replaces whatever was there.
		if _, err := parseLink(paste.Content); err == nil {
			p.input.SetValue(strings.TrimSpace(paste.Content))
			if m.useLink() {
				return nil
			}
		}
	}
	if p.mode != modeText {
		return nil
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return cmd
}

// pattern is the pattern the panel currently describes.
func (p *rulePanel) pattern() string {
	if p.mode == modeLink {
		return p.stops[p.stop].pattern
	}
	return strings.TrimSpace(p.input.Value())
}

func (m *uiModel) togglePrivate() {
	if m.panel.mode != modeDefault && m.panel.selected().App == "" {
		private := !m.newRule().Private
		m.panel.private = &private
	}
}

// newRule is the rule the panel would save. What the panel doesn't set comes from
// the rule being edited or updated, so choosing an app keeps the browser for links
// the app can't open. A new rule starts as private as its link is now.
func (m *uiModel) newRule() Rule {
	p := m.panel
	t := p.selected()
	// Keep the profile as it was written if it wasn't changed.
	if old := p.rule.target(); p.edit >= 0 && m.sameTarget(t, old) {
		t = old
	}
	rule := p.rule
	if p.edit < 0 {
		if i := sameRule(m.cfg.Rules, p.pattern()); i >= 0 {
			rule = m.cfg.Rules[i]
		} else {
			rule.Private = m.nowPrivate()
			// Other links that the pattern matches stay in the browser they open in now.
			if now := m.nowRule(); t.App != "" && now != nil {
				rule.Browser, rule.Profile = now.Browser, now.Profile
			}
		}
	}
	if p.private != nil {
		rule.Private = *p.private
	}
	rule.Match, rule.App = p.pattern(), t.App
	if t.App == "" {
		rule.Browser, rule.Profile = t.Browser, t.Profile
	}
	return rule
}

// links are used to check the pattern: the given one, recent ones, and examples.
func (m *uiModel) links() []string {
	var out []string
	if m.panel.link != nil {
		out = append(out, m.panel.link.String())
	}
	for _, e := range m.events {
		out = append(out, e.URL)
	}
	return append(out, exampleLinks(m.panel.pattern())...)
}

func (m *uiModel) savePanel() {
	p := m.panel
	target := p.selected()
	if p.mode == modeDefault {
		if m.change("Default is now "+m.label(target), func(cfg *Config) error {
			if err := validateBrowser(target.Browser, cfg); err != nil {
				return err
			}
			cfg.Default = target
			return nil
		}) {
			m.panel = nil
		}
		return
	}

	if p.edit < 0 && p.link != nil && m.sameTarget(target, m.nowTarget(p.given)) && m.newRule().Private == m.nowPrivate() {
		m.fail(errors.New("it already opens there. Choose a different browser or profile to make a rule"))
		return
	}
	rule, links := m.newRule(), m.links()
	var plan rulePlan
	if m.change("", func(cfg *Config) (err error) {
		if plan, err = planRule(cfg, rule, p.edit, links); err == nil {
			cfg.Rules = plan.cfg.Rules
		}
		return err
	}) {
		m.status = fmt.Sprintf("Saved rule #%d: %s → %s", plan.index+1, printable(rule.Match), m.ruleLabel(rule))
		m.cursor[tabRules] = plan.index
		m.panel = nil
	}
}

// ── view ──────────────────────────────────────────────────────────────────────

func (m *uiModel) panelHelp() string {
	switch p := m.panel; {
	case p.mode == modeDefault:
		return "↑/↓ or number choose   enter save   esc cancel"
	case p.mode == modeLink && p.edit >= 0:
		return "←/→ slide  1-9 open in  p private  paste link  enter save  e by hand  esc cancel"
	case p.mode == modeLink:
		return "←/→ slide   ↑/↓ or 1-9 open in   p private   enter save   e by hand   esc close"
	case isWebLink(p.input.Value()):
		return "enter use this link   esc cancel"
	}
	return "↑/↓ open in   ctrl+p private   enter save   esc cancel"
}

func isWebLink(text string) bool {
	_, err := parseLink(text)
	return err == nil
}

func (m *uiModel) panelView(space int) []string {
	p := m.panel
	if p.mode == modeDefault {
		head := []string{styleBold.Render("When no rule matches, open links in"), ""}
		return append(head, m.targetLines(space-len(head), nil)...)
	}

	var head []string
	var now *BrowserTarget
	if p.edit >= 0 {
		head = append(head, styleBold.Render(fmt.Sprintf("Edit rule #%d", p.edit+1)))
	} else if p.mode == modeText {
		head = append(head, styleBold.Render("New rule"))
	}
	if p.mode == modeLink {
		if p.link != p.given {
			head = append(head, styleFaint.Render("The address inside a redirect link from "+printable(p.given.Hostname())))
		}
		head = append(head, m.linkLines()...)
	} else {
		head = append(head, "  "+p.input.View())
	}
	head = append(head, "")
	if p.edit >= 0 {
		old := p.rule.target()
		now = &old
		head = append(head, "Was   "+printable(p.rule.Match)+" → "+m.ruleLabel(p.rule))
	}
	if p.link != nil {
		target := m.nowTarget(p.given)
		if now == nil {
			now = &target
		}
		label := m.label(target)
		if m.nowPrivate() {
			label += " [private]"
		}
		head = append(head, "Now   "+label+", "+m.reason(m.cfg, p.given.String()))
	}

	plan, message := m.planLines()
	head = append(head, message...)
	head = append(head, "", styleBold.Render("Open in"))

	var checks []string
	if plan != nil {
		checks = m.checkLines(plan)
	}
	// The list of browsers gives way last: at least three rows, then the checks.
	room := space - len(head) - min(len(p.targets), 3) - 1
	checks = checks[:max(min(len(checks), room), 0)]
	body := append(head, m.targetLines(space-len(head)-len(checks)-1, now)...)
	return append(append(body, ""), checks...)
}

// linkLines shows the link with the matching part underlined, scrolled so that
// the end of that part is on screen.
func (m *uiModel) linkLines() []string {
	s := m.panel.stops[m.panel.stop]
	text := linkText(m.panel.shown)
	width := max(m.width-2, 10)
	left := max(s.to-width+1, 0)
	right := left + width
	from := max(s.from, left)
	return []string{
		" " + styleFaint.Render(ansi.Cut(text, left, from)) + styleAccent.Render(ansi.Cut(text, from, s.to)) + styleFaint.Render(ansi.Cut(text, s.to, max(right, s.to))),
		" " + strings.Repeat(" ", from-left) + styleAccent.Render(strings.Repeat("━", max(s.to-from, 1))),
	}
}

// reason says why a link opens where it does.
func (m *uiModel) reason(cfg *Config, link string) string {
	if i := matchIndex(link, cfg); i >= 0 {
		return fmt.Sprintf("because of rule #%d %s", i+1, printable(cfg.Rules[i].Match))
	}
	return "because no rule matches"
}

// planLines describes what saving would do, or what is wrong with the pattern.
func (m *uiModel) planLines() (*rulePlan, []string) {
	p := m.panel
	pattern := p.pattern()
	if pattern == "" {
		return nil, []string{styleFaint.Render("A pattern can be example.com, *.example.com, example.com/path or regex:...")}
	}
	if p.mode == modeText && isWebLink(pattern) {
		return nil, []string{styleFaint.Render("That's a link. Press enter to choose how much of it to match.")}
	}
	plan, err := planRule(m.cfg, m.newRule(), p.edit, m.links())
	if err != nil {
		return nil, []string{styleBad.Render(err.Error())}
	}

	what := "Rule  "
	if p.mode == modeLink {
		what += styleAccent.Render(pattern) + "  "
	}
	rules := plan.cfg.Rules
	switch {
	case p.edit >= 0:
		what += fmt.Sprintf("stays at #%d", plan.index+1)
	case plan.replaced != nil:
		what += fmt.Sprintf("updates #%d, now %s", plan.index+1, m.ruleLabel(*plan.replaced))
	case plan.index+1 < len(rules):
		what += fmt.Sprintf("goes in at #%d, above %s", plan.index+1, printable(rules[plan.index+1].Match))
	default:
		what += fmt.Sprintf("goes in at #%d, after the others", plan.index+1)
	}
	lines := []string{what}

	if by := blockedBy(rules, plan.index); by >= 0 {
		lines = append(lines, styleBad.Render(fmt.Sprintf("It would never run, because rule #%d %s comes first", by+1, printable(rules[by].Match))))
	} else if p.link != nil {
		link := p.given.String()
		if i := matchIndex(link, plan.cfg); i != plan.index {
			target, _ := route(link, plan.cfg)
			lines = append(lines, styleBad.Render(fmt.Sprintf("This link would still open in %s, %s", m.label(target), m.reason(plan.cfg, link))))
		} else if app := rules[i].App; app != "" && appAddress(app, link) == "" {
			target, _ := route(link, plan.cfg)
			lines = append(lines, styleFaint.Render(fmt.Sprintf("The %s app can't open this link, so it opens in %s", app, m.label(target))))
		}
	}
	for i := plan.index + 1; i < len(rules); i++ {
		if blockedBy(rules, i) == plan.index {
			lines = append(lines, styleBad.Render(fmt.Sprintf("Rule #%d %s would never run", i+1, printable(rules[i].Match))))
			break
		}
	}
	return &plan, lines
}

func (m *uiModel) targetLines(space int, now *BrowserTarget) []string {
	p := m.panel
	if len(p.targets) == 0 {
		return []string{styleBad.Render("  No browsers configured. Add one on the Browsers tab.")}
	}
	visible := min(max(space, 1), len(p.targets))
	start := max(0, min(p.target-visible/2, len(p.targets)-visible))
	var lines []string
	for i := start; i < start+visible; i++ {
		number := " "
		if i < 9 && p.mode != modeText {
			number = fmt.Sprint(i + 1)
		}
		line := "  " + number + "  " + m.label(p.targets[i])
		if p.targets[i].Profile == "" && len(m.profilesOf(p.targets[i].Browser)) > 0 {
			line += " (last used profile)"
		}
		if i == p.target && p.mode != modeDefault && p.targets[i].App == "" && m.newRule().Private {
			line += " [private]"
		}
		if i == p.target {
			line = styleAccent.Render("▸ " + strings.TrimPrefix(line, "  "))
		}
		if now != nil && m.sameTarget(*now, p.targets[i]) {
			note := "   ← opens here now"
			if p.edit >= 0 {
				note = "   ← now"
			}
			line += styleFaint.Render(note)
		}
		lines = append(lines, line)
	}
	return lines
}

const (
	maxMatching    = 3
	maxNotMatching = 2
)

// checkLines shows what the rule would and wouldn't catch. Recent links come
// first, then made-up ones.
func (m *uiModel) checkLines(plan *rulePlan) []string {
	pattern := m.panel.pattern()
	site := ""
	if !isRegex(pattern) {
		site = siteOf(parsePattern(pattern).host)
	}

	var yes, no []string
	seen := map[string]bool{}
	check := func(link string, example bool) {
		u, err := url.Parse(link)
		if err != nil || u.Host == "" {
			return
		}
		u = innerAddress(u)
		text := printable(u.Host + strings.TrimSuffix(u.Path, "/"))
		if seen[text] {
			return
		}
		seen[text] = true
		note := ""
		if example {
			note = styleFaint.Render("  (example)")
		}
		width := max(m.width-44, 20)
		if matchIndex(link, plan.cfg) == plan.index {
			if target, _ := route(link, plan.cfg); plan.cfg.Rules[plan.index].App != "" && target.App == "" {
				note = styleFaint.Render("  opens in "+m.label(target)) + note
			}
			if len(yes) < maxMatching {
				yes = append(yes, styleGood.Render("✓ ")+ansi.Truncate(text, width, "…")+note)
			}
			return
		}
		// Links to unrelated sites say nothing about this pattern.
		if !example && site != "" && siteOf(strings.ToLower(u.Hostname())) != site {
			return
		}
		if len(no) < maxNotMatching {
			target, _ := route(link, plan.cfg)
			no = append(no, styleBad.Render("✗ ")+ansi.Truncate(text, width, "…")+styleFaint.Render("  stays in "+m.label(target))+note)
		}
	}

	if m.panel.link != nil {
		if m.panel.mode == modeText {
			check(m.panel.given.String(), false)
		} else { // already on screen
			seen[printable(m.panel.link.Host+strings.TrimSuffix(m.panel.link.Path, "/"))] = true
		}
	}
	for _, e := range m.events {
		check(e.URL, false)
	}
	for _, link := range exampleLinks(pattern) {
		if len(yes) >= 2 && matchIndex(link, plan.cfg) == plan.index {
			continue // enough to get the idea
		}
		check(link, true)
	}
	if len(yes)+len(no) == 0 {
		return []string{styleFaint.Render("To check a regex, paste a link first and then press e.")}
	}
	return append(yes, no...)
}
