package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SlimaineB/hop/internal/config"
)

// SettingsOptions wires the generic settings manager to the CLI.
type SettingsOptions struct {
	Sections []config.OptionSectionView
	Initial  string
	Save     func(section string, item map[string]any) error
	Delete   func(section, name string) error
	Reload   func() ([]config.OptionSectionView, error)
}

type settingsFormField struct {
	field   config.OptionField
	input   textinput.Model
	checked bool
}

type settingsForm struct {
	section  config.OptionSection
	original string
	fields   []settingsFormField
	focus    int
	err      string
}

func settingsInput(placeholder string) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = placeholder
	input.CharLimit = 500
	input.Width = 64
	return input
}

func newSettingsForm(section config.OptionSection, values map[string]any, original string) *settingsForm {
	form := &settingsForm{section: section, original: original}
	for _, field := range section.Fields {
		entry := settingsFormField{field: field}
		value := values[field.Key]
		if field.Type == "bool" {
			entry.checked = settingsBool(value)
		} else {
			entry.input = settingsInput(field.Placeholder)
			entry.input.SetValue(settingsValue(value, field.Type))
			entry.input.CursorEnd()
		}
		form.fields = append(form.fields, entry)
	}
	form.focusField(0)
	return form
}

func (f *settingsForm) focusField(index int) {
	if len(f.fields) == 0 {
		return
	}
	if index < 0 {
		index = len(f.fields) - 1
	}
	if index >= len(f.fields) {
		index = 0
	}
	for i := range f.fields {
		if i == index && f.fields[i].field.Type != "bool" {
			f.fields[i].input.Focus()
			f.fields[i].input.CursorEnd()
		} else {
			f.fields[i].input.Blur()
		}
	}
	f.focus = index
}

func (f *settingsForm) resize(width int) {
	for i := range f.fields {
		f.fields[i].input.Width = max(24, min(90, width-24))
	}
}

func (f *settingsForm) values() (map[string]any, error) {
	item := map[string]any{}
	for _, entry := range f.fields {
		key := entry.field.Key
		if key == "name" && f.original != "" {
			item[key] = f.original
			continue
		}
		switch entry.field.Type {
		case "bool":
			item[key] = entry.checked
		case "number":
			raw := strings.TrimSpace(entry.input.Value())
			if raw == "" {
				item[key] = 0
				continue
			}
			number, err := strconv.Atoi(raw)
			if err != nil {
				return nil, fmt.Errorf("%s must be a number", entry.field.Label)
			}
			item[key] = number
		case "list":
			item[key] = settingsList(entry.input.Value())
		default:
			item[key] = strings.TrimSpace(entry.input.Value())
		}
		if entry.field.Required && entry.field.Type != "bool" && settingsString(item[key]) == "" {
			return nil, fmt.Errorf("%s is required", entry.field.Label)
		}
	}
	if f.original != "" {
		item["name"] = f.original
	}
	if settingsString(item["name"]) == "" {
		return nil, errors.New("name is required")
	}
	return item, nil
}

// SettingsModel is the generic configuration editor.
type SettingsModel struct {
	opts SettingsOptions

	sections []config.OptionSectionView

	mode string

	sectionCursor int
	sectionOffset int

	current    int
	itemHits   []int
	itemCursor int
	itemOffset int

	query   string
	input   textinput.Model
	editing bool

	form          *settingsForm
	help          bool
	confirmDelete bool
	status        string

	width  int
	height int
}

func NewSettings(opts SettingsOptions) SettingsModel {
	input := textinput.New()
	input.Placeholder = "filter the current section"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := SettingsModel{
		opts:     opts,
		sections: append([]config.OptionSectionView(nil), opts.Sections...),
		mode:     "sections",
		input:    input,
		width:    110,
		height:   30,
	}
	return model
}

func (m SettingsModel) Init() tea.Cmd { return nil }

func (m SettingsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(80, m.width-16))
		if m.form != nil {
			m.form.resize(m.width)
		}
		m.ensureVisible()
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case statusMsg:
		if msg.err != nil {
			m.status = msg.text + ": " + msg.err.Error()
		} else {
			m.status = msg.text
		}
		return m, nil
	}
	return m, nil
}

func (m SettingsModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.form != nil {
		return m.handleFormKey(msg)
	}
	if m.help {
		switch key {
		case "esc", "?", "q", "enter":
			m.help = false
		}
		return m, nil
	}
	if m.confirmDelete {
		switch key {
		case "y", "enter":
			return m.deleteSelected()
		case "n", "esc":
			m.confirmDelete = false
			m.status = ""
		}
		return m, nil
	}
	if m.editing {
		switch key {
		case "enter", "tab":
			m.editing = false
			m.input.Blur()
			m.query = strings.TrimSpace(m.input.Value())
			m.input.SetValue(m.query)
			m.applyFilter("")
			return m, nil
		case "esc":
			m.editing = false
			m.input.Blur()
			m.query = ""
			m.input.SetValue("")
			m.applyFilter("")
			return m, nil
		}
		before := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.query = strings.TrimSpace(m.input.Value())
			m.applyFilter("")
		}
		return m, cmd
	}

	if m.mode == "sections" {
		switch key {
		case "q":
			return m, tea.Quit
		case "?":
			m.help = true
		case "up", "k":
			m.moveSection(-1)
		case "down", "j":
			m.moveSection(1)
		case "pgup":
			m.moveSection(-m.visibleRows())
		case "pgdown":
			m.moveSection(m.visibleRows())
		case "g":
			m.sectionCursor = 0
			m.ensureVisible()
		case "G":
			m.sectionCursor = max(0, len(m.sections)-1)
			m.ensureVisible()
		case "enter", "o", "l", "right":
			m.openSection()
		case "r":
			m.reload("")
		case "esc":
			m.status = ""
		}
		return m, nil
	}

	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
	case "up", "k":
		m.moveItem(-1)
	case "down", "j":
		m.moveItem(1)
	case "pgup":
		m.moveItem(-m.visibleRows())
	case "pgdown":
		m.moveItem(m.visibleRows())
	case "g":
		m.itemCursor = 0
		m.ensureVisible()
	case "G":
		m.itemCursor = max(0, len(m.itemHits)-1)
		m.ensureVisible()
	case "enter", "e":
		m.editSelected()
	case "a":
		m.addItem(nil)
	case "p":
		m.addPreset()
	case "d":
		if _, ok := m.selectedItem(); ok {
			m.confirmDelete = true
			m.status = ""
		}
	case "/", "i":
		m.editing = true
		m.input.Focus()
		m.input.SetValue(m.query)
		m.input.CursorEnd()
	case "r":
		m.reload("")
	case "esc", "h", "left":
		m.mode = "sections"
		m.query = ""
		m.input.SetValue("")
		m.status = ""
	}
	return m, nil
}

func (m SettingsModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.form = nil
		m.status = ""
		return m, nil
	case "tab":
		m.form.focusField(m.form.focus + 1)
		return m, nil
	case "shift+tab":
		m.form.focusField(m.form.focus - 1)
		return m, nil
	case "enter":
		return m.saveForm()
	}
	index := m.form.focus
	if m.form.fields[index].field.Type == "bool" {
		if key == " " {
			m.form.fields[index].checked = !m.form.fields[index].checked
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.form.fields[index].input, cmd = m.form.fields[index].input.Update(msg)
	m.form.err = ""
	return m, cmd
}

func (m SettingsModel) saveForm() (tea.Model, tea.Cmd) {
	form := m.form
	item, err := form.values()
	if err != nil {
		form.err = err.Error()
		return m, nil
	}
	if m.opts.Save == nil {
		form.err = "saving settings is not available"
		return m, nil
	}
	if err := m.opts.Save(form.section.ID, item); err != nil {
		form.err = err.Error()
		return m, nil
	}
	name := settingsString(item["name"])
	m.form = nil
	m.mode = "items"
	m.status = "saved " + name + " in " + form.section.Title
	m.reload(name)
	return m, nil
}

func (m SettingsModel) deleteSelected() (tea.Model, tea.Cmd) {
	m.confirmDelete = false
	item, ok := m.selectedItem()
	if !ok {
		return m, nil
	}
	if m.opts.Delete == nil {
		m.status = "deleting settings is not available"
		return m, nil
	}
	section := m.currentSection()
	if err := m.opts.Delete(section.ID, item.Name); err != nil {
		m.status = "delete " + item.Name + ": " + err.Error()
		return m, nil
	}
	m.status = "removed " + item.Name + " from " + section.Title
	m.reload("")
	return m, nil
}

func (m SettingsModel) currentSection() config.OptionSection {
	if m.current < 0 || m.current >= len(m.sections) {
		return config.OptionSection{}
	}
	return m.sections[m.current].OptionSection
}

func (m SettingsModel) selectedItem() (config.OptionItem, bool) {
	if m.itemCursor < 0 || m.itemCursor >= len(m.itemHits) {
		return config.OptionItem{}, false
	}
	if m.current < 0 || m.current >= len(m.sections) {
		return config.OptionItem{}, false
	}
	index := m.itemHits[m.itemCursor]
	items := m.sections[m.current].Items
	if index < 0 || index >= len(items) {
		return config.OptionItem{}, false
	}
	return items[index], true
}

func (m *SettingsModel) openSection() {
	if m.sectionCursor < 0 || m.sectionCursor >= len(m.sections) {
		return
	}
	m.current = m.sectionCursor
	m.mode = "items"
	m.query = ""
	m.input.SetValue("")
	m.itemCursor = 0
	m.itemOffset = 0
	m.status = ""
	m.applyFilter("")
}

func (m *SettingsModel) editSelected() {
	section := m.currentSection()
	if section.Immutable {
		m.status = section.Title + " only supports add and delete"
		return
	}
	item, ok := m.selectedItem()
	if !ok {
		return
	}
	m.form = newSettingsForm(section, item.Values, item.Name)
	m.form.resize(m.width)
	m.status = ""
}

func (m *SettingsModel) addItem(preset *config.OptionPreset) {
	section := m.currentSection()
	values := map[string]any{}
	if preset != nil {
		for key, value := range preset.Values {
			values[key] = value
		}
	}
	m.form = newSettingsForm(section, values, "")
	m.form.resize(m.width)
	m.status = ""
}

func (m *SettingsModel) addPreset() {
	section := m.currentSection()
	if len(section.Presets) == 0 {
		m.status = "no presets for " + section.Title
		return
	}
	preset := section.Presets[0]
	m.addItem(&preset)
}

func (m *SettingsModel) reload(focus string) {
	if m.opts.Reload != nil {
		sections, err := m.opts.Reload()
		if err != nil {
			m.status = "reload: " + err.Error()
			return
		}
		currentID := m.currentSection().ID
		m.sections = sections
		m.current = 0
		for i := range m.sections {
			if m.sections[i].ID == currentID {
				m.current = i
				m.sectionCursor = i
				break
			}
		}
	}
	m.applyFilter(focus)
}

func (m SettingsModel) visibleRows() int {
	return max(4, max(16, m.height)-8)
}

func (m *SettingsModel) moveSection(delta int) {
	if len(m.sections) == 0 {
		return
	}
	next := m.sectionCursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.sections) {
		next = len(m.sections) - 1
	}
	m.sectionCursor = next
	m.ensureVisible()
}

func (m *SettingsModel) moveItem(delta int) {
	if len(m.itemHits) == 0 {
		return
	}
	next := m.itemCursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.itemHits) {
		next = len(m.itemHits) - 1
	}
	m.itemCursor = next
	m.ensureVisible()
}

func (m *SettingsModel) ensureVisible() {
	rows := max(1, m.visibleRows())
	if m.mode == "sections" {
		if m.sectionCursor < m.sectionOffset {
			m.sectionOffset = m.sectionCursor
		}
		if m.sectionCursor >= m.sectionOffset+rows {
			m.sectionOffset = m.sectionCursor - rows + 1
		}
		if m.sectionOffset < 0 {
			m.sectionOffset = 0
		}
		return
	}
	if m.itemCursor < m.itemOffset {
		m.itemOffset = m.itemCursor
	}
	if m.itemCursor >= m.itemOffset+rows {
		m.itemOffset = m.itemCursor - rows + 1
	}
	if m.itemOffset < 0 {
		m.itemOffset = 0
	}
}

func (m *SettingsModel) applyFilter(focus string) {
	m.itemHits = m.itemHits[:0]
	if m.current < 0 || m.current >= len(m.sections) {
		m.itemCursor = 0
		m.itemOffset = 0
		return
	}
	terms := strings.Fields(strings.ToLower(m.query))
	for i, item := range m.sections[m.current].Items {
		if settingsMatches(item, terms) {
			m.itemHits = append(m.itemHits, i)
		}
	}
	if focus != "" {
		for cursor, index := range m.itemHits {
			if strings.EqualFold(m.sections[m.current].Items[index].Name, focus) {
				m.itemCursor = cursor
				break
			}
		}
	}
	if m.itemCursor >= len(m.itemHits) {
		m.itemCursor = max(0, len(m.itemHits)-1)
	}
	if m.itemCursor < 0 {
		m.itemCursor = 0
	}
	m.ensureVisible()
}

func settingsMatches(item config.OptionItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(item.Name + " " + fmt.Sprintf("%v", item.Values))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func (m SettingsModel) View() string {
	if m.form != nil {
		return m.formView()
	}
	if m.help {
		return m.helpView()
	}
	width := max(60, m.width)
	height := max(18, m.height)
	header := m.headerView(width)
	footer := m.footerView(width)
	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer) - 1
	if bodyHeight < 6 {
		bodyHeight = 6
	}
	listWidth := width * 50 / 100
	if listWidth < 42 {
		listWidth = 42
	}
	if listWidth > width-36 {
		listWidth = width - 36
	}
	if listWidth < 30 {
		listWidth = 30
	}
	previewWidth := width - listWidth - 1
	if previewWidth < 30 {
		previewWidth = 30
		listWidth = max(28, width-previewWidth-1)
	}
	body := lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.bodyView(listWidth, bodyHeight),
		" ",
		m.previewView(previewWidth, bodyHeight),
	)
	return strings.Join([]string{header, body, footer}, "\n")
}

func (m SettingsModel) headerView(width int) string {
	line := styleTitle.Render("hop · settings")
	if m.mode == "items" {
		line += styleDim.Render(" / ") + styleTitle.Render(m.currentSection().Title)
	}
	count := len(m.sections)
	if m.mode == "items" {
		count = len(m.sections[m.current].Items)
	}
	line += "  " + styleChip.Render(fmt.Sprintf("%d entries", count))
	filter := styleMuted.Render("enter opens a section")
	if m.mode == "items" {
		filter = styleMuted.Render("enter edits · a adds · d deletes")
	}
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m SettingsModel) bodyView(width, height int) string {
	rows := max(1, height-2)
	content := make([]string, 0, rows)
	if m.mode == "sections" {
		content = append(content, styleSection.Render(clip(fmt.Sprintf("SECTIONS  %d", len(m.sections)), width-4)))
		if len(m.sections) == 0 {
			content = append(content, styleMuted.Render("  no settings sections"))
		}
		start := min(m.sectionOffset, max(0, len(m.sections)-1))
		for i := start; i < len(m.sections) && len(content) < rows; i++ {
			section := m.sections[i]
			badge := styleDim.Render("●")
			nameWidth := max(12, width/2-4)
			line := badge + " " + padRight(clip(section.Title, nameWidth), nameWidth)
			remaining := width - 4 - lipgloss.Width(line) - 2
			if remaining > 4 {
				line += " " + styleMuted.Render(clip(fmt.Sprintf("%d entries", len(section.Items)), remaining))
			}
			if i == m.sectionCursor {
				content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(clip(line, width-6)))
			} else {
				content = append(content, "  "+clip(line, width-6))
			}
			if len(content) < rows && section.Description != "" {
				content = append(content, "  "+styleDim.Render(clip(section.Description, width-4)))
			}
		}
	} else {
		section := m.currentSection()
		content = append(content, styleSection.Render(clip(fmt.Sprintf("ENTRIES  %d", len(m.itemHits)), width-4)))
		if len(m.itemHits) == 0 {
			content = append(content, styleMuted.Render("  no entries in this section"))
			if len(content) < rows {
				content = append(content, styleDim.Render("  press a to add one"))
			}
		}
		start := min(m.itemOffset, max(0, len(m.itemHits)-1))
		for cursor := start; cursor < len(m.itemHits) && len(content) < rows; cursor++ {
			index := m.itemHits[cursor]
			item := m.sections[m.current].Items[index]
			badge := styleDim.Render("●")
			nameWidth := max(12, width/2-4)
			line := badge + " " + padRight(clip(item.Name, nameWidth), nameWidth)
			remaining := width - 4 - lipgloss.Width(line) - 2
			if remaining > 4 {
				summary := settingsSummary(item)
				if summary != "" {
					line += " " + styleDim.Render(clip(summary, remaining))
				}
			}
			if cursor == m.itemCursor {
				content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(clip(line, width-6)))
			} else {
				content = append(content, "  "+clip(line, width-6))
			}
		}
		if section.Immutable && len(m.itemHits) > 0 && len(content) < rows {
			content = append(content, "", styleDim.Render("  this section only supports add and delete"))
		}
	}
	for len(content) < rows {
		content = append(content, "")
	}
	if len(content) > rows {
		content = content[:rows]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(content, "\n"))
}

func (m SettingsModel) previewView(width, height int) string {
	if m.mode == "sections" {
		if m.sectionCursor < 0 || m.sectionCursor >= len(m.sections) {
			return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a section"))
		}
		section := m.sections[m.sectionCursor]
		lines := []string{
			styleTitle.Render(clip(section.Title, max(16, width-4))),
			styleMuted.Render(fmt.Sprintf("%d entries", len(section.Items))),
			"",
			styleSection.Render("SECTION"),
			styleMuted.Render(clip(dashTUI(section.Description), max(16, width-4))),
		}
		if len(section.Presets) > 0 {
			lines = append(lines, "", styleSection.Render("PRESETS"))
			for _, preset := range section.Presets {
				lines = append(lines, styleMuted.Render("· ")+clip(preset.Label, max(8, width-6)))
			}
		}
		if section.Immutable {
			lines = append(lines, "", styleDim.Render("this section only supports add and delete"))
		}
		lines = append(lines, "", styleDim.Render("enter opens this section"))
		return renderSettingsPanel(lines, width, height)
	}
	item, ok := m.selectedItem()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select an entry"))
	}
	section := m.currentSection()
	lines := []string{
		styleTitle.Render(clip(item.Name, max(16, width-4))),
		styleMuted.Render(section.Title),
		"",
		styleSection.Render("VALUES"),
	}
	values := 0
	for _, field := range section.Fields {
		if field.Key == "name" {
			continue
		}
		value, ok := item.Values[field.Key]
		if !ok {
			continue
		}
		text := settingsValue(value, field.Type)
		if text == "" {
			continue
		}
		label := padRight(field.Label, 16)
		lines = append(lines, styleMuted.Render(label)+clip(text, max(8, width-18)))
		values++
	}
	if values == 0 {
		lines = append(lines, styleMuted.Render("(no values)"))
	}
	lines = append(lines, "", styleDim.Render("enter edits · d deletes · esc back"))
	return renderSettingsPanel(lines, width, height)
}

func renderSettingsPanel(lines []string, width, height int) string {
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func settingsSummary(item config.OptionItem) string {
	parts := make([]string, 0, 4)
	for _, key := range []string{"base_url", "host", "url", "bucket", "root", "env", "context", "command", "title", "type"} {
		value, ok := item.Values[key]
		if !ok {
			continue
		}
		text := settingsString(value)
		if text == "" || text == item.Name {
			continue
		}
		if key == "host" {
			if port := settingsString(item.Values["port"]); port != "" && port != "0" {
				text += ":" + port
			}
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, " · ")
}

func (m SettingsModel) footerView(width int) string {
	keys := [][2]string{}
	if m.mode == "sections" {
		keys = [][2]string{{"enter", "open"}, {"r", "reload"}, {"?", "help"}, {"q", "quit"}}
	} else {
		section := m.currentSection()
		if !section.Immutable {
			keys = append(keys, [2]string{"enter", "edit"})
		}
		keys = append(keys, [2]string{"a", "add"})
		if len(section.Presets) > 0 {
			keys = append(keys, [2]string{"p", "preset"})
		}
		keys = append(keys, [2]string{"d", "delete"}, [2]string{"/", "filter"},
			[2]string{"r", "reload"}, [2]string{"esc", "back"}, [2]string{"?", "help"}, [2]string{"q", "quit"})
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + clip(strings.Join(parts, "  "), width)
	if m.status != "" {
		footer += "\n" + clip(styleMuted.Render(m.status), width)
	} else if m.confirmDelete {
		if item, ok := m.selectedItem(); ok {
			footer += "\n" + clip(styleWarn.Render("delete "+item.Name+"? y/enter confirm · n/esc cancel"), width)
		}
	}
	return footer
}

func (m SettingsModel) formView() string {
	width := max(60, m.width)
	action := "add " + strings.ToLower(m.form.section.Title)
	if m.form.original != "" {
		action = "edit " + m.form.original
	}
	lines := []string{
		styleTitle.Render("hop · settings / " + m.form.section.Title),
		styleMuted.Render(action),
		"",
	}
	for i := range m.form.fields {
		entry := &m.form.fields[i]
		label := entry.field.Label
		if entry.field.Required {
			label += " *"
		}
		if i == m.form.focus {
			label = styleSelected.Render(" " + label + " ")
		} else {
			label = styleLabel.Render(label)
		}
		lines = append(lines, label)
		if entry.field.Type == "bool" {
			box := "[ ]"
			if entry.checked {
				box = "[x]"
			}
			lines = append(lines, "  "+styleQuery.Render(box)+" "+styleDim.Render(entry.field.Placeholder))
		} else {
			lines = append(lines, entry.input.View())
		}
	}
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render("tab next · space toggles options · enter save · esc cancel"))
	return styleBoxActive.Width(max(56, width-2)).Render(strings.Join(lines, "\n"))
}

func (m SettingsModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · settings"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("   move selection"),
		styleHelpKey.Render("enter") + styleDim.Render("         open a section or edit an entry"),
		styleHelpKey.Render("a") + styleDim.Render("             add an entry to the current section"),
		styleHelpKey.Render("p") + styleDim.Render("             add from a preset (GitLab, GitHub, Bitbucket…)"),
		styleHelpKey.Render("d") + styleDim.Render("             delete the selected entry"),
		styleHelpKey.Render("esc") + styleDim.Render("           back to the section list"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter entries in the current section"),
		styleHelpKey.Render("r") + styleDim.Render("             reload the configuration"),
		styleHelpKey.Render("q") + styleDim.Render("             quit"),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}

func settingsValue(value any, typ string) string {
	if value == nil {
		return ""
	}
	switch typ {
	case "list":
		switch typed := value.(type) {
		case []string:
			return strings.Join(typed, ", ")
		case []any:
			parts := make([]string, 0, len(typed))
			for _, item := range typed {
				parts = append(parts, settingsString(item))
			}
			return strings.Join(parts, ", ")
		}
	}
	return settingsString(value)
}

func settingsString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return ""
	default:
		return fmt.Sprint(typed)
	}
}

func settingsBool(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return typed == "true"
	default:
		return false
	}
}

func settingsList(value string) []string {
	out := make([]string, 0)
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
