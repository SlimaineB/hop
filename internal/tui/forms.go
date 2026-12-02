package tui

import "strings"

func formSubmitHint(fields int, hasBool bool, submit string) string {
	if submit == "" {
		submit = "save"
	}
	if fields <= 1 {
		return "enter " + submit + " · esc cancel"
	}
	parts := []string{"tab/↓ next", "shift+tab/↑ prev"}
	if hasBool {
		parts = append(parts, "space toggle")
	}
	parts = append(parts, "enter "+submit, "esc cancel")
	return strings.Join(parts, " · ")
}

func formFieldLabel(label string, required, focused bool) string {
	if required {
		label += " *"
	}
	if focused {
		return styleSelected.Render(" " + label + " ")
	}
	return styleLabel.Render(label)
}

func formBoolLine(checked bool, note string) string {
	box := "[ ]"
	if checked {
		box = "[x]"
	}
	line := "  " + styleQuery.Render(box)
	if note != "" {
		line += " " + styleDim.Render(note)
	}
	return line
}
