package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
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
	lines := []string{styleTitle.Render("hop · contexts"), ""}

	lines = append(lines, styleSection.Render("HOP CONTEXT"))
	if len(m.opts.HopContexts) == 0 {
		lines = append(lines, styleMuted.Render("  (none configured)"))
	}
	for i, name := range m.opts.HopContexts {
		marker := "  "
		if m.contextSection == 0 && i == m.contextCursor {
			marker = "› "
		}
		suffix := ""
		if name == m.opts.HopContext {
			suffix = styleChipOK.Render(" active")
		}
		lines = append(lines, marker+name+suffix)
	}

	lines = append(lines, "", styleSection.Render("KUBE CONTEXTS"))
	if len(m.opts.KubeContexts) == 0 {
		lines = append(lines, styleMuted.Render("  (no kubeconfig contexts)"))
	}
	for i, choice := range m.opts.KubeContexts {
		marker := "  "
		if m.contextSection == 1 && i == m.contextCursor {
			marker = "› "
		}
		box := "[x]"
		if m.contextExcluded[choice.Name] {
			box = "[ ]"
		}
		label := choice.Display
		if label == "" {
			label = choice.Name
		}
		detail := choice.Name
		if choice.Env != "" {
			detail += " · " + choice.Env
		}
		lines = append(lines, fmt.Sprintf("%s%s %-28s %s",
			marker, box, clip(label, 28), styleDim.Render(clip(detail, max(10, width-42)))))
	}

	lines = append(lines, "")
	lines = append(lines, styleDim.Render("tab section · ↑↓ move · space toggle · enter switch · s save · esc close"))
	if m.status != "" {
		lines = append(lines, "", styleDim.Render(m.status))
	}
	return styleBox.
		BorderForeground(colorAccent2).
		Padding(1, 2).
		Width(max(48, width-6)).
		Render(strings.Join(lines, "\n"))
}
