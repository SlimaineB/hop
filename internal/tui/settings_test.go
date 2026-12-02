package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/config"
)

func TestSettingsAddVMFromTUI(t *testing.T) {
	var savedSection string
	var saved map[string]any
	sections := []config.OptionSectionView{{
		OptionSection: config.OptionSection{
			ID:    "servers",
			Title: "Servers / VMs",
			Fields: []config.OptionField{
				{Key: "name", Label: "Name", Type: "text", Required: true},
				{Key: "host", Label: "Host", Type: "text"},
				{Key: "disable_metrics", Label: "Disable /metrics", Type: "bool"},
			},
		},
	}}
	model := NewSettings(SettingsOptions{
		Sections: sections,
		Save: func(section string, item map[string]any) error {
			savedSection = section
			saved = item
			return nil
		},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, _ = updated.Update(keyRunes("a"))
	settings := updated.(SettingsModel)
	if settings.form == nil {
		t.Fatal("a did not open the form")
	}
	settings.form.fields[0].input.SetValue("db01")
	settings.form.fields[1].input.SetValue("10.0.0.12")
	settings.form.fields[2].checked = true
	updated, _ = settings.Update(tea.KeyMsg{Type: tea.KeyEnter})
	settings = updated.(SettingsModel)
	if settings.form != nil {
		t.Fatalf("form still open: %s", settings.form.err)
	}
	if savedSection != "servers" || saved["name"] != "db01" || saved["host"] != "10.0.0.12" {
		t.Fatalf("saved section=%q item=%+v", savedSection, saved)
	}
	if saved["disable_metrics"] != true {
		t.Fatalf("disable_metrics = %v", saved["disable_metrics"])
	}
}

func TestSettingsFormNavigatesWithArrows(t *testing.T) {
	sections := []config.OptionSectionView{{
		OptionSection: config.OptionSection{
			ID:    "servers",
			Title: "Servers / VMs",
			Fields: []config.OptionField{
				{Key: "name", Label: "Name", Type: "text", Required: true},
				{Key: "host", Label: "Host", Type: "text"},
			},
		},
	}}
	model := NewSettings(SettingsOptions{Sections: sections})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, _ = updated.Update(keyRunes("a"))
	settings := updated.(SettingsModel)
	if settings.form == nil || settings.form.focus != 0 {
		t.Fatalf("form focus = %+v", settings.form)
	}
	updated, _ = settings.Update(tea.KeyMsg{Type: tea.KeyDown})
	settings = updated.(SettingsModel)
	if settings.form.focus != 1 {
		t.Fatalf("down focus = %d", settings.form.focus)
	}
	updated, _ = settings.Update(tea.KeyMsg{Type: tea.KeyUp})
	settings = updated.(SettingsModel)
	if settings.form.focus != 0 {
		t.Fatalf("up focus = %d", settings.form.focus)
	}
	updated, _ = settings.Update(tea.KeyMsg{Type: tea.KeyTab})
	settings = updated.(SettingsModel)
	if settings.form.focus != 1 {
		t.Fatalf("tab focus = %d", settings.form.focus)
	}
	updated, _ = settings.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	settings = updated.(SettingsModel)
	if settings.form.focus != 0 {
		t.Fatalf("shift+tab focus = %d", settings.form.focus)
	}
}
