//go:build !handler

package main

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

type settingKind int

const (
	settingRemove settingKind = iota // the on/off switch
	settingParam
	settingExcept
)

// settingRow is a line on the Settings tab. index is the place in the list for
// its kind, or -1 for the line that adds a new entry.
type settingRow struct {
	kind  settingKind
	index int
	value string
}

// settingEdit is an entry being typed.
type settingEdit struct {
	row   settingRow
	input textinput.Model
}

// settingList returns the config list a row belongs to.
func settingList(cfg *Config, kind settingKind) *[]string {
	if kind == settingParam {
		return &cfg.Tracking.Params
	}
	return &cfg.Tracking.Except
}

func (m *uiModel) settings() []settingRow {
	rows := []settingRow{{kind: settingRemove}}
	for _, kind := range []settingKind{settingParam, settingExcept} {
		for i, value := range *settingList(m.cfg, kind) {
			rows = append(rows, settingRow{kind, i, value})
		}
		rows = append(rows, settingRow{kind: kind, index: -1})
	}
	return rows
}

func (m *uiModel) selectedSetting() settingRow {
	rows := m.settings()
	return rows[min(m.cursor[tabSettings], len(rows)-1)]
}

func (m *uiModel) updateSettings(key string) tea.Cmd {
	row := m.selectedSetting()
	switch key {
	case "enter", "e", "space":
		if row.kind != settingRemove {
			return m.editSetting(row)
		}
		remove := !m.cfg.Tracking.Remove
		done := "Links open unchanged"
		if remove {
			done = "Tracking parameters are removed from links"
		}
		m.change(done, func(cfg *Config) error {
			cfg.Tracking.Remove = remove
			return nil
		})
	case "d", "delete":
		m.deleting = row.value != ""
	}
	return nil
}

func (m *uiModel) editSetting(row settingRow) tea.Cmd {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "a name like ref, or campaign_* for any ending"
	if row.kind == settingExcept {
		input.Placeholder = "a site like example.com, *.example.com or example.com/path"
	}
	input.SetWidth(max(m.width-6, 20))
	input.SetValue(row.value)
	m.setting = &settingEdit{row, input}
	return m.setting.input.Focus()
}

func (m *uiModel) updateSettingEdit(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			m.setting = nil
			return nil
		case "enter":
			m.saveSetting()
			return nil
		}
	}
	var cmd tea.Cmd
	m.setting.input, cmd = m.setting.input.Update(msg)
	return cmd
}

func (m *uiModel) saveSetting() {
	row := m.setting.row
	value := strings.TrimSpace(m.setting.input.Value())
	if m.change("Saved "+printable(value), func(cfg *Config) error {
		validate := validateParam
		if row.kind == settingExcept {
			validate = validatePattern
		}
		if err := validate(value); err != nil {
			return err
		}
		list := settingList(cfg, row.kind)
		if i := slices.Index(*list, value); i >= 0 && i != row.index {
			return errors.New("that is already in the list")
		}
		if row.index < 0 {
			*list = append(*list, value)
		} else {
			(*list)[row.index] = value
		}
		return nil
	}) {
		m.setting = nil
	}
}

func (m *uiModel) deleteSetting() {
	row := m.selectedSetting()
	m.change("Deleted "+printable(row.value), func(cfg *Config) error {
		list := settingList(cfg, row.kind)
		*list = slices.Delete(*list, row.index, row.index+1)
		return nil
	})
}

func (m *uiModel) settingRows() []string {
	var rows []string
	for _, row := range m.settings() {
		label, value := "", printable(row.value)
		if row.index < 0 {
			value = styleFaint.Render("+ add")
		}
		switch first := row.index == 0 || row.index < 0 && len(*settingList(m.cfg, row.kind)) == 0; {
		case row.kind == settingRemove:
			label, value = "Remove tracking parameters", styleFaint.Render("○ off")
			if m.cfg.Tracking.Remove {
				value = styleGood.Render("● on")
			}
		case first && row.kind == settingParam:
			label = "Also remove"
		case first:
			label = "Leave alone"
		}
		rows = append(rows, pad(label, 28)+value)
	}
	return rows
}

func (m *uiModel) settingEditView() []string {
	title := "Parameter to remove from links"
	if m.setting.row.kind == settingExcept {
		title = "Site whose links are left alone"
	}
	return []string{styleBold.Render(title), "", "  " + m.setting.input.View()}
}

// settingExample shows what the settings do to a made-up link, with the removed
// parameters struck through.
func (m *uiModel) settingExample() []string {
	const page = "https://example.com/page"
	params := []string{"id=42", "utm_source=news", "fbclid=abc"}
	for _, name := range m.cfg.Tracking.Params {
		if validateParam(name) == nil {
			params = append(params, url.QueryEscape(strings.TrimSuffix(name, "*"))+"=1")
			break
		}
	}
	link := page + "?" + strings.Join(params, "&")
	opens := m.cfg.linkToOpen(link)

	result := "opens unchanged"
	if opens != link {
		result = "opens " + styleGood.Render(opens)
		for i, param := range params {
			if m.cfg.Tracking.removes(param) {
				params[i] = styleRemoved.Render(param)
			}
		}
	}
	return []string{
		"",
		styleBold.Render("Example"),
		"  " + page + "?" + strings.Join(params, "&"),
		"  → " + result,
		"",
		styleFaint.Render("Signed links can break, so leave those sites alone."),
	}
}
