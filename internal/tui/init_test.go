package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestInitCreatesConfig(t *testing.T) {
	created := false
	model := NewInit(InitOptions{
		Path: "/tmp/hop/config.yaml",
		Create: func() (string, error) {
			created = true
			return "/tmp/hop/config.yaml", nil
		},
	})
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	result := updated.(InitModel)
	if !created || !result.Created() {
		t.Fatalf("created = %v, model = %v", created, result.Created())
	}
}

func TestInitQuitDoesNotCreate(t *testing.T) {
	created := false
	model := NewInit(InitOptions{
		Path: "/tmp/hop/config.yaml",
		Create: func() (string, error) {
			created = true
			return "/tmp/hop/config.yaml", nil
		},
	})
	updated, cmd := model.Update(keyRune("q"))
	if cmd == nil {
		t.Fatal("q should quit")
	}
	if created || updated.(InitModel).Created() {
		t.Fatal("q must not create the config")
	}
}
