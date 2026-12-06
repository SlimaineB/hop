package web

import (
	"context"
	"net/http"
	"time"

	"github.com/SlimaineB/hop/internal/attention"
	"github.com/SlimaineB/hop/internal/dashboard"
	"github.com/SlimaineB/hop/internal/diag"
)

type attentionData struct {
	Title  string
	Script string
}

func (s *Server) handleAttention(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	s.render(w, http.StatusOK, "attention.html", attentionData{
		Title:  "Attention",
		Script: "attention.js",
	})
}

func (s *Server) handleAPIAttention(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	var overview *dashboard.Overview
	var reports []*diag.Report
	errors := []string{}
	if s.dashboard != nil {
		result, err := s.dashboard.Overview(ctx, false)
		if err != nil {
			errors = append(errors, "dashboard: "+err.Error())
		} else {
			overview = result
		}
	}
	if s.diagEngine != nil && len(s.options.Apps) > 0 {
		reports = s.diagEngine.DiagnoseApps(ctx, s.options.Apps)
	}
	view := attention.Build(overview, reports)
	view.Errors = append(errors, view.Errors...)
	writeJSON(w, http.StatusOK, view)
}
