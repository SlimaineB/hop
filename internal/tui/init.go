package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type InitOptions struct {
	Path   string
	Create func() (string, error)
}

type InitModel struct {
	opts InitOptions

	width  int
	height int

	created bool
	status  string
	err     string
}

func NewInit(opts InitOptions) InitModel {
	return InitModel{opts: opts, width: 100, height: 28}
}

func (m InitModel) Init() tea.Cmd { return nil }

func (m InitModel) Created() bool { return m.created }

func (m InitModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "q", "esc":
			return m, tea.Quit
		case "enter", "i":
			if m.created {
				return m, tea.Quit
			}
			if m.opts.Create == nil {
				m.err = "creating the config is not available"
				return m, nil
			}
			path, err := m.opts.Create()
			if err != nil {
				m.err = err.Error()
				return m, nil
			}
			m.created = true
			m.err = ""
			m.status = "config created: " + path
		}
	}
	return m, nil
}

func (m InitModel) View() string {
	width := max(60, m.width)
	height := max(18, m.height)
	lines := []string{
		styleTitle.Render("hop · first run"),
		"",
		styleMuted.Render("No config file found at"),
		styleQuery.Render(clip(m.opts.Path, max(20, width-8))),
		"",
		styleSection.Render("GET STARTED"),
		styleHelpKey.Render("enter / i") + styleDim.Render("  create a starter config"),
		styleHelpKey.Render("q") + styleDim.Render("          quit without creating a file"),
		"",
		styleDim.Render("The starter config documents servers, apps, shortcuts, providers,"),
		styleDim.Render("Git roots, registries, file sources and workspaces."),
		"",
		styleDim.Render("After creation, use the menu or 'hop settings' to add servers, apps and more."),
	}
	if m.created {
		lines = append(lines, "", styleChipOK.Render("✓ "+m.status), "", styleDim.Render("press enter to open the menu"))
	}
	if m.err != "" {
		lines = append(lines, "", styleErr.Render(clip(m.err, max(20, width-8))))
	}
	for len(lines) < height-2 {
		lines = append(lines, "")
	}
	if len(lines) > height-2 {
		lines = lines[:height-2]
	}
	body := styleBox.Width(max(56, width-2)).Render(strings.Join(lines, "\n"))
	return body
}
