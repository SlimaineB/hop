package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/doctor"
)

type doctorData struct {
	Title  string
	Script string
	Online bool
}

func (s *Server) handleDoctor(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	s.render(w, http.StatusOK, "doctor.html", doctorData{
		Title:  "Doctor",
		Script: "doctor.js",
	})
}

func (s *Server) handleAPIDoctor(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	online := r.URL.Query().Get("online") == "1"
	cfg := s.options.Config
	if cfg == nil {
		var err error
		cfg, _, err = config.Load(strings.TrimSpace(s.options.ConfigPath))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	report := doctor.Run(ctx, cfg, s.options.ConfigPath, doctor.Options{Online: online, Timeout: 8 * time.Second})
	writeJSON(w, http.StatusOK, report)
}
