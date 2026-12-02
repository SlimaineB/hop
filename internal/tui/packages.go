package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SlimaineB/hop/internal/config"
)

// PackageItem is one container image shown by the package manager.
type PackageItem struct {
	Image      string
	Registry   string
	Repository string
	Type       string
	Provider   string
	Tags       string
	Pull       string
	WebURL     string
	Explicit   bool
}

// RegistryItem is one container registry shown by the package manager.
type RegistryItem struct {
	Name        string   `json:"name"`
	Host        string   `json:"host"`
	Type        string   `json:"type,omitempty"`
	Username    string   `json:"username,omitempty"`
	UsernameEnv string   `json:"username_env,omitempty"`
	TokenEnv    string   `json:"token_env,omitempty"`
	Images      []string `json:"images,omitempty"`
}

// PackageOptions wires the package manager to the CLI.
type PackageOptions struct {
	Items            []PackageItem
	Registries       []RegistryItem
	Initial          string
	OpenURL          func(url string) error
	CopyText         func(value string) error
	Add              func(image string) error
	Remove           func(image string) error
	SaveRegistry     func(item map[string]any) error
	DeleteRegistry   func(name string) error
	Reload           func() ([]PackageItem, error)
	ReloadRegistries func() ([]RegistryItem, error)
	PackagesOnly     bool
	RegistriesOnly   bool
}

var registrySection = config.OptionSection{
	ID:    "container_registries",
	Title: "Container registries",
	Fields: []config.OptionField{
		{Key: "name", Label: "Name", Type: "text", Placeholder: "ghcr", Required: true},
		{Key: "host", Label: "Host", Type: "text", Placeholder: "ghcr.io", Required: true},
		{Key: "type", Label: "Type", Type: "text", Placeholder: "ghcr, gitlab, docker or registry"},
		{Key: "username", Label: "Username", Type: "text", Placeholder: "me"},
		{Key: "username_env", Label: "Username env", Type: "text", Placeholder: "GHCR_USER"},
		{Key: "token_env", Label: "Token env", Type: "text", Placeholder: "GHCR_TOKEN"},
		{Key: "images", Label: "Images", Type: "list", Placeholder: "group/app, group/api"},
	},
}

type packageForm struct {
	input textinput.Model
	err   string
}

func newPackageForm() *packageForm {
	input := textinput.New()
	input.Placeholder = "ex: ghcr.io/org/app:latest"
	input.CharLimit = 500
	input.Width = 64
	input.Focus()
	input.CursorEnd()
	return &packageForm{input: input}
}

func (f *packageForm) resize(width int) {
	f.input.Width = max(24, min(90, width-24))
}

// PackagesModel is the interactive package manager.
type PackagesModel struct {
	opts PackageOptions

	all          []PackageItem
	hits         []PackageItem
	registries   []RegistryItem
	registryHits []RegistryItem
	registryMode bool
	savedQuery   string
	query        string
	input        textinput.Model

	width  int
	height int

	cursor int
	offset int

	editing               bool
	help                  bool
	form                  *packageForm
	registryForm          *settingsForm
	registryCursor        int
	registryOffset        int
	confirmDelete         bool
	confirmRegistryDelete bool
	status                string
}

func NewPackages(opts PackageOptions) PackagesModel {
	input := textinput.New()
	input.Placeholder = "filter packages"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := PackagesModel{
		opts:       opts,
		all:        append([]PackageItem(nil), opts.Items...),
		registries: append([]RegistryItem(nil), opts.Registries...),
		query:      strings.TrimSpace(opts.Initial),
		input:      input,
		width:      110,
		height:     30,
	}
	model.input.SetValue(model.query)
	model.input.CursorEnd()
	model.applyFilter("")
	return model
}

// NewRegistries opens the container registry manager directly.
func NewRegistries(opts PackageOptions) PackagesModel {
	opts.RegistriesOnly = true
	input := textinput.New()
	input.Placeholder = "filter registries"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := PackagesModel{
		opts:         opts,
		registries:   append([]RegistryItem(nil), opts.Registries...),
		registryMode: true,
		input:        input,
		width:        110,
		height:       30,
	}
	model.input.SetValue(model.query)
	model.input.CursorEnd()
	model.applyFilter("")
	return model
}

func (m PackagesModel) Init() tea.Cmd { return nil }

func (m PackagesModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(80, m.width-16))
		if m.form != nil {
			m.form.resize(m.width)
		}
		if m.registryForm != nil {
			m.registryForm.resize(m.width)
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

func (m PackagesModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.form != nil {
		return m.handleFormKey(msg)
	}
	if m.registryForm != nil {
		return m.handleRegistryFormKey(msg)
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
	if m.confirmRegistryDelete {
		switch key {
		case "y", "enter":
			return m.deleteSelectedRegistry()
		case "n", "esc":
			m.confirmRegistryDelete = false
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
			m.input.SetValue(m.query)
			m.applyFilter("")
			return m, nil
		}
		before := m.input.Value()
		focus := m.selectedImage()
		if m.registryMode {
			focus = m.selectedRegistryName()
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.query = strings.TrimSpace(m.input.Value())
			m.applyFilter(focus)
		}
		return m, cmd
	}

	if m.registryMode {
		return m.handleRegistryKey(msg)
	}

	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
	case "R":
		if m.opts.PackagesOnly {
			m.status = "container registries are managed by hop registries"
			return m, nil
		}
		m.registryMode = true
		m.savedQuery = m.query
		m.query = ""
		m.input.SetValue("")
		m.registryCursor = 0
		m.registryOffset = 0
		m.status = ""
		m.applyFilter("")
	case "/", "i":
		m.editing = true
		m.input.Focus()
		m.input.SetValue(m.query)
		m.input.CursorEnd()
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.visibleRows())
	case "pgdown":
		m.moveCursor(m.visibleRows())
	case "g":
		m.cursor = 0
		m.ensureVisible()
	case "G":
		m.cursor = max(0, len(m.hits)-1)
		m.ensureVisible()
	case "enter", "o":
		return m, m.openCmd()
	case "y":
		return m, m.copyCmd()
	case "a":
		m.form = newPackageForm()
		m.form.resize(m.width)
		m.status = ""
	case "d":
		if item, ok := m.selected(); ok && item.Explicit {
			m.confirmDelete = true
			m.status = ""
		} else if ok {
			m.status = "only packages.images entries can be removed"
		}
	case "r":
		m.reload(m.selectedImage())
	case "esc":
		m.status = ""
	}
	return m, nil
}

func (m PackagesModel) handleRegistryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
	case "esc", "R":
		if m.opts.RegistriesOnly {
			return m, tea.Quit
		}
		m.registryMode = false
		m.query = m.savedQuery
		m.input.SetValue(m.query)
		m.status = ""
		m.applyFilter("")
	case "/", "i":
		m.editing = true
		m.input.Focus()
		m.input.SetValue(m.query)
		m.input.CursorEnd()
	case "up", "k":
		m.moveRegistryCursor(-1)
	case "down", "j":
		m.moveRegistryCursor(1)
	case "pgup":
		m.moveRegistryCursor(-m.registryRows())
	case "pgdown":
		m.moveRegistryCursor(m.registryRows())
	case "g":
		m.registryCursor = 0
		m.ensureRegistryVisible()
	case "G":
		m.registryCursor = max(0, len(m.registryHits)-1)
		m.ensureRegistryVisible()
	case "a":
		m.openRegistryForm(nil)
	case "e":
		if item, ok := m.selectedRegistry(); ok {
			m.openRegistryForm(&item)
		}
	case "d":
		if _, ok := m.selectedRegistry(); ok {
			m.confirmRegistryDelete = true
			m.status = ""
		}
	case "r":
		m.reloadRegistries(m.selectedRegistryName())
	}
	return m, nil
}

func (m PackagesModel) handleRegistryFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.registryForm = nil
		m.status = ""
		return m, nil
	case "tab", "down":
		m.registryForm.focusField(m.registryForm.focus + 1)
		return m, nil
	case "shift+tab", "up":
		m.registryForm.focusField(m.registryForm.focus - 1)
		return m, nil
	case "enter":
		return m.saveRegistryForm()
	}
	if m.registryForm.focus >= 0 && m.registryForm.focus < len(m.registryForm.fields) {
		field := &m.registryForm.fields[m.registryForm.focus]
		if field.field.Type != "bool" {
			var cmd tea.Cmd
			field.input, cmd = field.input.Update(msg)
			m.registryForm.err = ""
			return m, cmd
		}
	}
	return m, nil
}

func (m PackagesModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.form = nil
		m.status = ""
		return m, nil
	case "enter":
		return m.saveForm()
	}
	var cmd tea.Cmd
	m.form.input, cmd = m.form.input.Update(msg)
	m.form.err = ""
	return m, cmd
}

func (m PackagesModel) saveForm() (tea.Model, tea.Cmd) {
	form := m.form
	image := strings.TrimSpace(form.input.Value())
	if image == "" {
		form.err = "image is required"
		return m, nil
	}
	if m.opts.Add == nil {
		form.err = "adding packages is not available"
		return m, nil
	}
	if err := m.opts.Add(image); err != nil {
		form.err = err.Error()
		return m, nil
	}
	m.form = nil
	m.status = "added package " + image
	m.reload(image)
	return m, nil
}

func (m *PackagesModel) openRegistryForm(item *RegistryItem) {
	values := map[string]any{}
	original := ""
	if item != nil {
		original = item.Name
		values = map[string]any{
			"name":         item.Name,
			"host":         item.Host,
			"type":         item.Type,
			"username":     item.Username,
			"username_env": item.UsernameEnv,
			"token_env":    item.TokenEnv,
			"images":       strings.Join(item.Images, ", "),
		}
	}
	m.registryForm = newSettingsForm(registrySection, values, original)
	m.registryForm.resize(m.width)
	m.status = ""
}

func (m PackagesModel) saveRegistryForm() (tea.Model, tea.Cmd) {
	form := m.registryForm
	values, err := form.values()
	if err != nil {
		form.err = err.Error()
		return m, nil
	}
	if m.opts.SaveRegistry == nil {
		form.err = "saving registries is not available"
		return m, nil
	}
	if err := m.opts.SaveRegistry(values); err != nil {
		form.err = err.Error()
		return m, nil
	}
	name := settingsString(values["name"])
	m.registryForm = nil
	m.status = "saved registry " + name
	m.reloadRegistries(name)
	return m, nil
}

func (m PackagesModel) deleteSelectedRegistry() (tea.Model, tea.Cmd) {
	item, ok := m.selectedRegistry()
	m.confirmRegistryDelete = false
	if !ok {
		return m, nil
	}
	if m.opts.DeleteRegistry == nil {
		m.status = "remove is not available"
		return m, nil
	}
	if err := m.opts.DeleteRegistry(item.Name); err != nil {
		m.status = "remove registry: " + err.Error()
		return m, nil
	}
	m.status = "removed registry " + item.Name
	m.reloadRegistries("")
	return m, nil
}

func (m PackagesModel) deleteSelected() (tea.Model, tea.Cmd) {
	item, ok := m.selected()
	m.confirmDelete = false
	if !ok {
		return m, nil
	}
	if m.opts.Remove == nil {
		m.status = "remove is not available"
		return m, nil
	}
	if err := m.opts.Remove(item.Image); err != nil {
		m.status = "remove: " + err.Error()
		return m, nil
	}
	m.status = "removed " + item.Image
	m.reload("")
	return m, nil
}

func (m PackagesModel) openCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok || item.WebURL == "" || m.opts.OpenURL == nil {
		return nil
	}
	open := m.opts.OpenURL
	url := item.WebURL
	return func() tea.Msg {
		if err := open(url); err != nil {
			return statusMsg{text: "open " + item.Image, err: err}
		}
		return statusMsg{text: "opened " + item.Image}
	}
}

func (m PackagesModel) copyCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	value := item.Pull
	if value == "" {
		value = item.Image
	}
	copyText := m.opts.CopyText
	return func() tea.Msg {
		if copyText == nil {
			return statusMsg{text: "copy " + value, err: fmt.Errorf("copy is not available")}
		}
		if err := copyText(value); err != nil {
			return statusMsg{text: "copy " + value, err: err}
		}
		return statusMsg{text: "copied " + value}
	}
}

func (m *PackagesModel) reload(focus string) {
	if m.opts.Reload == nil {
		m.applyFilter(focus)
		return
	}
	items, err := m.opts.Reload()
	if err != nil {
		m.status = "reload: " + err.Error()
		m.applyFilter(focus)
		return
	}
	m.all = items
	m.applyFilter(focus)
}

func (m *PackagesModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, item := range m.all {
		if matchesPackage(item, terms) {
			m.hits = append(m.hits, item)
		}
	}
	if focus != "" {
		for i, item := range m.hits {
			if item.Image == focus {
				m.cursor = i
				break
			}
		}
	}
	if m.cursor >= len(m.hits) {
		m.cursor = max(0, len(m.hits)-1)
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.ensureVisible()
	m.applyRegistryFilter(focus)
}

func (m PackagesModel) selectedRegistry() (RegistryItem, bool) {
	if m.registryCursor < 0 || m.registryCursor >= len(m.registryHits) {
		return RegistryItem{}, false
	}
	return m.registryHits[m.registryCursor], true
}

func (m PackagesModel) selectedRegistryName() string {
	item, ok := m.selectedRegistry()
	if !ok {
		return ""
	}
	return item.Name
}

func (m *PackagesModel) moveRegistryCursor(delta int) {
	if len(m.registryHits) == 0 {
		return
	}
	next := m.registryCursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.registryHits) {
		next = len(m.registryHits) - 1
	}
	m.registryCursor = next
	m.ensureRegistryVisible()
}

func (m *PackagesModel) ensureRegistryVisible() {
	rows := max(1, m.registryRows())
	if m.registryCursor < m.registryOffset {
		m.registryOffset = m.registryCursor
	}
	if m.registryCursor >= m.registryOffset+rows {
		m.registryOffset = m.registryCursor - rows + 1
	}
	if m.registryOffset < 0 {
		m.registryOffset = 0
	}
}

func (m PackagesModel) registryRows() int { return max(4, max(16, m.height)-8) }

func (m *PackagesModel) reloadRegistries(focus string) {
	if m.opts.ReloadRegistries == nil {
		m.applyFilter(focus)
		return
	}
	items, err := m.opts.ReloadRegistries()
	if err != nil {
		m.status = "reload registries: " + err.Error()
		m.applyFilter(focus)
		return
	}
	m.registries = items
	m.applyFilter(focus)
}

func (m *PackagesModel) applyRegistryFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.registryHits = m.registryHits[:0]
	for _, item := range m.registries {
		if matchesRegistry(item, terms) {
			m.registryHits = append(m.registryHits, item)
		}
	}
	if focus != "" {
		for i, item := range m.registryHits {
			if item.Name == focus {
				m.registryCursor = i
				break
			}
		}
	}
	if m.registryCursor >= len(m.registryHits) {
		m.registryCursor = max(0, len(m.registryHits)-1)
	}
	if m.registryCursor < 0 {
		m.registryCursor = 0
	}
	m.ensureRegistryVisible()
}

func matchesRegistry(item RegistryItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.Name, item.Host, item.Type, item.Username, item.UsernameEnv, item.TokenEnv, strings.Join(item.Images, " "),
	}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func matchesPackage(item PackageItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.Image, item.Registry, item.Repository, item.Type, item.Provider, item.Tags, item.Pull,
	}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func (m PackagesModel) selected() (PackageItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return PackageItem{}, false
	}
	return m.hits[m.cursor], true
}

func (m PackagesModel) selectedImage() string {
	item, ok := m.selected()
	if !ok {
		return ""
	}
	return item.Image
}

func (m *PackagesModel) moveCursor(delta int) {
	if len(m.hits) == 0 {
		return
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.hits) {
		next = len(m.hits) - 1
	}
	m.cursor = next
	m.ensureVisible()
}

func (m *PackagesModel) ensureVisible() {
	rows := max(1, m.visibleRows())
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m PackagesModel) visibleRows() int { return max(4, max(16, m.height)-8) }

func (m PackagesModel) View() string {
	if m.form != nil {
		return m.formView()
	}
	if m.registryForm != nil {
		return m.registryFormView()
	}
	if m.help {
		return m.helpView()
	}
	if m.registryMode {
		return m.registryView()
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
		m.listView(listWidth, bodyHeight),
		" ",
		m.previewView(previewWidth, bodyHeight),
	)
	return strings.Join([]string{header, body, footer}, "\n")
}

func (m PackagesModel) headerView(width int) string {
	line := styleTitle.Render("hop · packages") + "  " + styleChip.Render(fmt.Sprintf("%d found", len(m.all)))
	filter := styleMuted.Render("type to filter")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m PackagesModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("PACKAGES  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		content = append(content, styleMuted.Render("  no packages found"))
		content = append(content, styleDim.Render("  press a to add an image, r to search remote images"))
	}
	start := m.offset
	if start > len(m.hits) {
		start = len(m.hits)
	}
	for i := start; i < len(m.hits) && len(content) < rows+1; i++ {
		item := m.hits[i]
		badge := styleDim.Render("●")
		if item.Explicit {
			badge = styleOK.Render("✓")
		}
		nameWidth := max(14, width/2-2)
		line := badge + " " + padRight(clip(item.Image, nameWidth), nameWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		if remaining > 4 {
			label := item.Type
			if label == "" {
				label = item.Provider
			}
			if item.Registry != "" {
				label = item.Registry + " · " + label
			}
			line += " " + styleMuted.Render(clip(label, remaining))
		}
		if i == m.cursor {
			content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(clip(line, width-6)))
		} else {
			content = append(content, "  "+clip(line, width-6))
		}
	}
	for len(content) < rows {
		content = append(content, "")
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(content, "\n"))
}

func (m PackagesModel) previewView(width, height int) string {
	item, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a package"))
	}
	kind := item.Type
	if kind == "" {
		kind = item.Provider
	}
	if kind == "" {
		kind = "container registry"
	}
	lines := []string{
		styleTitle.Render(clip(item.Image, max(16, width-4))),
		styleMuted.Render(kind),
		"",
		styleSection.Render("IMAGE"),
		styleMuted.Render("registry ") + dashTUI(item.Registry),
		styleMuted.Render("repo     ") + dashTUI(item.Repository),
		styleMuted.Render("type     ") + dashTUI(kind),
		styleMuted.Render("provider ") + dashTUI(item.Provider),
	}
	if item.Tags != "" {
		lines = append(lines, "", styleSection.Render("TAGS"), styleMuted.Render(clip(item.Tags, max(16, width-4))))
	}
	if item.Pull != "" {
		lines = append(lines, "", styleSection.Render("PULL"), styleMuted.Render(clip(item.Pull, max(16, width-4))))
	}
	if item.WebURL != "" {
		lines = append(lines, "", styleSection.Render("WEB"), styleMuted.Render(clip(item.WebURL, max(16, width-4))))
	}
	if item.Explicit {
		lines = append(lines, "", styleChipInfo.Render("configured in packages.images"))
	}
	lines = append(lines, "", styleDim.Render("enter opens · y copies pull · a adds image · d removes"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m PackagesModel) registryView() string {
	width := max(60, m.width)
	height := max(18, m.height)
	header := m.registryHeaderView(width)
	footer := m.registryFooterView(width)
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
		m.registryListView(listWidth, bodyHeight),
		" ",
		m.registryPreviewView(previewWidth, bodyHeight),
	)
	return strings.Join([]string{header, body, footer}, "\n")
}

func (m PackagesModel) registryHeaderView(width int) string {
	line := styleTitle.Render("hop · registries") + "  " + styleChip.Render(fmt.Sprintf("%d configured", len(m.registryHits)))
	filter := styleMuted.Render("type to filter")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m PackagesModel) registryListView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("REGISTRIES  %d", len(m.registryHits)), width-4))}
	if len(m.registryHits) == 0 {
		content = append(content, styleMuted.Render("  no registries configured"))
		content = append(content, styleDim.Render("  press a to add a registry"))
	}
	start := m.registryOffset
	if start > len(m.registryHits) {
		start = len(m.registryHits)
	}
	for i := start; i < len(m.registryHits) && len(content) < rows+1; i++ {
		item := m.registryHits[i]
		badge := styleOK.Render("●")
		nameWidth := max(12, width/2-2)
		line := badge + " " + padRight(clip(item.Name, nameWidth), nameWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		if remaining > 4 {
			meta := item.Host
			if item.Type != "" {
				meta = item.Type + " · " + meta
			}
			line += " " + styleMuted.Render(clip(meta, remaining))
		}
		if i == m.registryCursor {
			content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(clip(line, width-6)))
		} else {
			content = append(content, "  "+clip(line, width-6))
		}
	}
	for len(content) < rows {
		content = append(content, "")
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(content, "\n"))
}

func (m PackagesModel) registryPreviewView(width, height int) string {
	item, ok := m.selectedRegistry()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a registry"))
	}
	kind := item.Type
	if kind == "" {
		kind = "container registry"
	}
	lines := []string{
		styleTitle.Render(clip(item.Name, max(16, width-4))),
		styleMuted.Render(kind),
		"",
		styleSection.Render("REGISTRY"),
		styleMuted.Render("host       ") + dashTUI(item.Host),
		styleMuted.Render("type       ") + dashTUI(kind),
		styleMuted.Render("username   ") + dashTUI(item.Username),
		styleMuted.Render("user env   ") + dashTUI(item.UsernameEnv),
		styleMuted.Render("token env  ") + dashTUI(item.TokenEnv),
	}
	if len(item.Images) > 0 {
		lines = append(lines, "", styleSection.Render("IMAGES"))
		for _, image := range item.Images {
			lines = append(lines, styleMuted.Render(clip("  "+image, max(16, width-4))))
		}
	}
	if m.opts.RegistriesOnly {
		lines = append(lines, "", styleDim.Render("a adds · e edits · d removes · esc quits"))
	} else {
		lines = append(lines, "", styleDim.Render("a adds · e edits · d removes · R back to packages"))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m PackagesModel) registryFormView() string {
	width := max(56, m.width)
	title := "add registry"
	if m.registryForm.original != "" {
		title = "edit registry " + m.registryForm.original
	}
	lines := []string{styleTitle.Render("hop · " + title), ""}
	for i := range m.registryForm.fields {
		field := &m.registryForm.fields[i]
		lines = append(lines, formFieldLabel(field.field.Label, field.field.Required, i == m.registryForm.focus))
		lines = append(lines, field.input.View())
	}
	lines = append(lines, "", styleDim.Render("saved to container_registries in your hop config"))
	if m.registryForm.err != "" {
		lines = append(lines, "", styleErr.Render(m.registryForm.err))
	}
	lines = append(lines, "", styleDim.Render(formSubmitHint(len(m.registryForm.fields), false, "save")))
	return styleBoxActive.Width(max(48, width-2)).Render(strings.Join(lines, "\n"))
}

func (m PackagesModel) registryFooterView(width int) string {
	keys := [][2]string{
		{"a", "add registry"}, {"e", "edit"}, {"d", "remove"}, {"/", "filter"},
		{"r", "reload"}, {"?", "help"}, {"q", "quit"},
	}
	if !m.opts.RegistriesOnly {
		keys = append(keys[:5], append([][2]string{{"R", "packages"}}, keys[5:]...)...)
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + clip(strings.Join(parts, "  "), width)
	if m.status != "" {
		footer += "\n" + clip(styleMuted.Render(m.status), width)
	} else if m.confirmRegistryDelete {
		if item, ok := m.selectedRegistry(); ok {
			footer += "\n" + clip(styleWarn.Render("remove registry "+item.Name+"? y/enter confirm · n/esc cancel"), width)
		}
	}
	return footer
}

func (m PackagesModel) footerView(width int) string {
	keys := [][2]string{
		{"enter", "open"}, {"y", "copy pull"}, {"a", "add image"}, {"d", "remove"},
		{"/", "filter"}, {"r", "search"}, {"?", "help"}, {"q", "quit"},
	}
	if !m.opts.PackagesOnly {
		keys = append(keys[:6], append([][2]string{{"R", "registries"}}, keys[6:]...)...)
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + clip(strings.Join(parts, "  "), width)
	if m.status != "" {
		footer += "\n" + clip(styleMuted.Render(m.status), width)
	} else if m.confirmDelete {
		if item, ok := m.selected(); ok {
			footer += "\n" + clip(styleWarn.Render("remove "+item.Image+" from config? y/enter confirm · n/esc cancel"), width)
		}
	}
	return footer
}

func (m PackagesModel) formView() string {
	width := max(56, m.width)
	lines := []string{styleTitle.Render("hop · add package"), ""}
	lines = append(lines, formFieldLabel("image", true, true))
	lines = append(lines, m.form.input.View())
	lines = append(lines, "", styleDim.Render("added to packages.images in your hop config"))
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render(formSubmitHint(1, false, "save")))
	return styleBoxActive.Width(max(48, width-2)).Render(strings.Join(lines, "\n"))
}

func (m PackagesModel) helpView() string {
	if m.registryMode {
		lines := []string{
			styleTitle.Render("hop · registries"),
			"",
			styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
			styleHelpKey.Render("a") + styleDim.Render("           add a registry"),
			styleHelpKey.Render("e") + styleDim.Render("           edit the selected registry"),
			styleHelpKey.Render("d") + styleDim.Render("           remove the selected registry"),
			styleHelpKey.Render("/ or i") + styleDim.Render("      filter registries"),
			styleHelpKey.Render("r") + styleDim.Render("           reload registries"),
		}
		if m.opts.RegistriesOnly {
			lines = append(lines, styleHelpKey.Render("esc")+styleDim.Render("             quit"))
		} else {
			lines = append(lines, styleHelpKey.Render("R or esc")+styleDim.Render("     back to packages"))
		}
		lines = append(lines, styleHelpKey.Render("q")+styleDim.Render("           quit"))
		return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
	}
	lines := []string{
		styleTitle.Render("hop · packages"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("enter / o") + styleDim.Render("   open the registry page"),
		styleHelpKey.Render("y") + styleDim.Render("           copy the docker pull command"),
		styleHelpKey.Render("a") + styleDim.Render("           add an image to packages.images"),
		styleHelpKey.Render("d") + styleDim.Render("           remove a configured image"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter packages"),
		styleHelpKey.Render("r") + styleDim.Render("           search remote images again"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
	}
	if !m.opts.PackagesOnly {
		lines = append(lines[:len(lines)-1], append([]string{styleHelpKey.Render("R") + styleDim.Render("           manage registries and registry types")}, lines[len(lines)-1:]...)...)
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
