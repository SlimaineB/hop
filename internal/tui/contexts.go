package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ContextChoice is a Kubernetes context offered by the context panel.
type ContextChoice struct {
	Name     string
	Cluster  string
	Env      string
	Display  string
	Included bool
}

// Outcome tells the CLI to reload or switch hop context after the TUI exits.
type Outcome struct {
	HopContext string
	Reload     bool
}

// Outcome returns the pending action requested from the context panel.
func (m Model) Outcome() *Outcome { return m.outcome }

func (m *Model) openContextMode() {
	m.contextMode = true
	m.contextSection = 0
	m.contextCursor = 0
	m.contextExcluded = map[string]bool{}
	for _, choice := range m.opts.KubeContexts {
		if !choice.Included {
			m.contextExcluded[choice.Name] = true
		}
	}
	for i, name := range m.opts.HopContexts {
		if name == m.opts.HopContext {
			m.contextCursor = i
			break
		}
	}
}

func (m Model) contextLength(section int) int {
	if section == 0 {
		return len(m.opts.HopContexts)
	}
	return len(m.opts.KubeContexts)
}

func (m Model) handleContextKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc", "c":
		m.contextMode = false
		return m, nil
	case "tab", "shift+tab":
		switch {
		case len(m.opts.HopContexts) == 0:
			m.contextSection = 1
		case len(m.opts.KubeContexts) == 0:
			m.contextSection = 0
		default:
			m.contextSection = 1 - m.contextSection
		}
		m.contextCursor = 0
		return m, nil
	case "up", "k":
		if m.contextCursor > 0 {
			m.contextCursor--
		}
		return m, nil
	case "down", "j":
		if m.contextCursor < m.contextLength(m.contextSection)-1 {
			m.contextCursor++
		}
		return m, nil
	}

	if m.contextSection == 0 {
		if (key == "enter" || key == " ") && len(m.opts.HopContexts) > 0 {
			name := m.opts.HopContexts[m.contextCursor]
			if name != "" && name != m.opts.HopContext {
				m.outcome = &Outcome{HopContext: name}
				return m, tea.Quit
			}
		}
		return m, nil
	}

	if len(m.opts.KubeContexts) == 0 {
		return m, nil
	}
	switch key {
	case " ", "enter":
		name := m.opts.KubeContexts[m.contextCursor].Name
		if m.contextExcluded[name] {
			delete(m.contextExcluded, name)
		} else {
			m.contextExcluded[name] = true
		}
	case "s":
		if m.opts.SaveKubeExclusions == nil {
			m.status = "context editing is disabled"
			return m, nil
		}
		excluded := make([]string, 0, len(m.contextExcluded))
		for name := range m.contextExcluded {
			excluded = append(excluded, name)
		}
		sort.Strings(excluded)
		if err := m.opts.SaveKubeExclusions(excluded); err != nil {
			m.status = "save contexts: " + err.Error()
			return m, nil
		}
		m.outcome = &Outcome{Reload: true}
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) contextView() string {
	width := max(60, m.width)
	height := max(18, m.height)
	header := m.contextHeaderView(width)
	footer := m.contextFooterView(width)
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
		m.contextListView(listWidth, bodyHeight),
		" ",
		m.contextDetailView(previewWidth, bodyHeight),
	)
	return strings.Join([]string{header, body, footer}, "\n")
}

func (m Model) contextHeaderView(width int) string {
	line := styleTitle.Render("hop · contexts")
	line += "  " + styleChip.Render(fmt.Sprintf("%d hop", len(m.opts.HopContexts)))
	line += " " + styleChip.Render(fmt.Sprintf("%d kube", len(m.opts.KubeContexts)))
	if m.opts.HopContext != "" {
		line += " " + styleChipOK.Render("active "+m.opts.HopContext)
	}
	hint := styleMuted.Render("tab switches section · ↑↓ moves · enter applies")
	return clip(line, width) + "\n" + clip(hint, width)
}

func (m Model) contextListView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("HOP CONTEXTS  %d", len(m.opts.HopContexts)), width-4))}
	if len(m.opts.HopContexts) == 0 {
		content = append(content, styleMuted.Render("  (none configured)"))
	}
	for i, name := range m.opts.HopContexts {
		if len(content) >= rows+1 {
			break
		}
		badge := styleDim.Render("●")
		meta := ""
		if name == m.opts.HopContext {
			badge = styleOK.Render("●")
			meta = "active"
		}
		nameWidth := max(10, width/2-4)
		line := badge + " " + padRight(clip(name, nameWidth), nameWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		if remaining > 4 && meta != "" {
			line += " " + styleMuted.Render(clip(meta, remaining))
		}
		if m.contextSection == 0 && i == m.contextCursor {
			content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(clip(line, width-6)))
		} else {
			content = append(content, "  "+clip(line, width-6))
		}
	}
	if len(content) < rows+1 {
		content = append(content, "")
	}
	if len(content) < rows+1 {
		content = append(content, styleSection.Render(clip(fmt.Sprintf("KUBE CONTEXTS  %d", len(m.opts.KubeContexts)), width-4)))
	}
	if len(m.opts.KubeContexts) == 0 && len(content) < rows+1 {
		content = append(content, styleMuted.Render("  (no kubeconfig contexts)"))
	}
	for i, choice := range m.opts.KubeContexts {
		if len(content) >= rows+1 {
			break
		}
		box := "[x]"
		boxStyle := styleOK
		if m.contextExcluded[choice.Name] {
			box = "[ ]"
			boxStyle = styleDim
		}
		label := choice.Display
		if label == "" {
			label = choice.Name
		}
		nameWidth := max(10, width/2-4)
		line := boxStyle.Render(box) + " " + padRight(clip(label, nameWidth), nameWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		meta := choice.Name
		if choice.Env != "" {
			meta += " · " + choice.Env
		}
		if remaining > 4 {
			line += " " + styleMuted.Render(clip(meta, remaining))
		}
		if m.contextSection == 1 && i == m.contextCursor {
			content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(clip(line, width-6)))
		} else {
			content = append(content, "  "+clip(line, width-6))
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

func (m Model) contextDetailView(width, height int) string {
	lines := []string{}
	if m.contextSection == 0 {
		if m.contextCursor < 0 || m.contextCursor >= len(m.opts.HopContexts) {
			return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a hop context"))
		}
		name := m.opts.HopContexts[m.contextCursor]
		state := "inactive"
		if name == m.opts.HopContext {
			state = "active"
		}
		lines = []string{
			styleTitle.Render(clip(name, max(16, width-4))),
			styleMuted.Render("hop context"),
			"",
			styleSection.Render("CONTEXT"),
			styleMuted.Render("name     ") + dashTUI(name),
			styleMuted.Render("state    ") + dashTUI(state),
			"",
			styleDim.Render("enter switches hop context · esc closes"),
		}
	} else {
		if m.contextCursor < 0 || m.contextCursor >= len(m.opts.KubeContexts) {
			return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a kube context"))
		}
		choice := m.opts.KubeContexts[m.contextCursor]
		label := choice.Display
		if label == "" {
			label = choice.Name
		}
		state := "included"
		if m.contextExcluded[choice.Name] {
			state = "excluded"
		}
		lines = []string{
			styleTitle.Render(clip(label, max(16, width-4))),
			styleMuted.Render("kube context"),
			"",
			styleSection.Render("CONTEXT"),
			styleMuted.Render("name     ") + dashTUI(choice.Name),
			styleMuted.Render("cluster  ") + dashTUI(choice.Cluster),
			styleMuted.Render("env      ") + dashTUI(choice.Env),
			styleMuted.Render("state    ") + dashTUI(state),
			"",
			styleDim.Render("space toggles inclusion · s saves · esc closes"),
		}
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m Model) contextFooterView(width int) string {
	keys := [][2]string{
		{"tab", "section"}, {"↑↓", "move"}, {"space", "toggle"},
		{"enter", "switch"}, {"s", "save"}, {"esc", "close"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + clip(strings.Join(parts, "  "), width)
	if m.status != "" {
		footer += "\n" + clip(styleMuted.Render(m.status), width)
	}
	return footer
}
