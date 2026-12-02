package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type packageCopyRequest struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

func (s *Server) handleAPIPackagesRegistries(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.options.Packages == nil {
		writeError(w, http.StatusServiceUnavailable, errText("container registry service unavailable"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"registries": s.options.Packages.Registries()})
}

func (s *Server) handleAPIPackagesCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.options.Packages == nil {
		writeError(w, http.StatusServiceUnavailable, errText("container registry service unavailable"))
		return
	}
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errText("cross-origin registry copies are not allowed"))
		return
	}
	var req packageCopyRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.Source = strings.TrimSpace(req.Source)
	req.Destination = strings.TrimSpace(req.Destination)
	if req.Source == "" || req.Destination == "" {
		writeError(w, http.StatusBadRequest, errText("source and destination are required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	result, err := s.options.Packages.Copy(ctx, req.Source, req.Destination)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
