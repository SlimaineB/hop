package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/files"
)

type filesListData struct {
	Source  string        `json:"source,omitempty"`
	Path    string        `json:"path,omitempty"`
	Target  string        `json:"target,omitempty"`
	Parent  string        `json:"parent,omitempty"`
	Entries []files.Entry `json:"entries"`
	Errors  []string      `json:"errors,omitempty"`
}

type filesStatData struct {
	Source string      `json:"source"`
	Path   string      `json:"path"`
	Target string      `json:"target"`
	Entry  files.Entry `json:"entry"`
}

type filesDeleteRequest struct {
	Target    string `json:"target"`
	Recursive bool   `json:"recursive"`
}

type filesCopyRequest struct {
	Src             string `json:"src"`
	Dst             string `json:"dst"`
	Recursive       bool   `json:"recursive"`
	Concurrency     int    `json:"concurrency"`
	PartConcurrency int    `json:"part_concurrency"`
	PartSizeMB      int64  `json:"part_size_mb"`
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if r.URL.Path != "/files" {
		http.NotFound(w, r)
		return
	}
	if s.options.Files == nil {
		s.render(w, http.StatusServiceUnavailable, "error.html", errorData{
			Title:   "Files unavailable",
			Message: "No file or S3 source is configured for this UI instance.",
		})
		return
	}
	s.render(w, http.StatusOK, "files.html", dashboardData{
		Title:  "Files",
		Script: "files.js",
	})
}

func (s *Server) handleAPIFilesSources(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.options.Files == nil {
		writeError(w, http.StatusServiceUnavailable, errText("files unavailable"))
		return
	}
	type sourceInfo struct {
		Name    string   `json:"name"`
		Type    string   `json:"type"`
		Bucket  string   `json:"bucket,omitempty"`
		Buckets []string `json:"buckets,omitempty"`
		Env     string   `json:"env,omitempty"`
	}
	sources := s.options.Files.Sources()
	out := make([]sourceInfo, 0, len(sources))
	for _, source := range sources {
		info := sourceInfo{Name: source.Name(), Type: source.Type()}
		if bucket, ok := source.(*files.S3); ok {
			info.Bucket = bucket.Bucket()
			info.Buckets = bucket.Buckets()
			info.Env = bucket.Env()
		}
		out = append(out, info)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": out})
}

func (s *Server) handleAPIFilesList(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.options.Files == nil {
		writeError(w, http.StatusServiceUnavailable, errText("files unavailable"))
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	if target == "" {
		entries, errs := s.options.Files.ListAllType(ctx, strings.TrimSpace(r.URL.Query().Get("type")))
		payload := filesListData{Entries: entries}
		for _, err := range errs {
			payload.Errors = append(payload.Errors, err.Error())
		}
		writeJSON(w, http.StatusOK, payload)
		return
	}

	source, rel, err := s.options.Files.Resolve(target)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if source == nil {
		writeError(w, http.StatusBadRequest, errText("target is required"))
		return
	}
	entries, err := s.options.Files.List(ctx, target)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	parent, _ := s.options.Files.Parent(target)
	writeJSON(w, http.StatusOK, filesListData{
		Source:  source.Name(),
		Path:    rel,
		Target:  target,
		Parent:  parent,
		Entries: entries,
	})
}

func (s *Server) handleAPIFilesStat(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.options.Files == nil {
		writeError(w, http.StatusServiceUnavailable, errText("files unavailable"))
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	if target == "" {
		writeError(w, http.StatusBadRequest, errText("target is required"))
		return
	}
	source, rel, err := s.options.Files.Resolve(target)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if source == nil {
		writeError(w, http.StatusBadRequest, errText("target is required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	entry, err := source.Stat(ctx, rel)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, filesStatData{
		Source: source.Name(),
		Path:   rel,
		Target: target,
		Entry:  entry,
	})
}

func (s *Server) handleAPIFilesCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.options.Files == nil {
		writeError(w, http.StatusServiceUnavailable, errText("files unavailable"))
		return
	}
	var req filesCopyRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.Src = strings.TrimSpace(req.Src)
	req.Dst = strings.TrimSpace(req.Dst)
	if req.Src == "" || req.Dst == "" {
		writeError(w, http.StatusBadRequest, errText("src and dst are required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	result, err := s.options.Files.CopyWithOptions(ctx, req.Src, req.Dst, files.TransferOptions{
		PartSize:        req.PartSizeMB << 20,
		PartConcurrency: req.PartConcurrency,
		Concurrency:     req.Concurrency,
		Recursive:       req.Recursive,
	})
	if result.Objects == 0 && err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	errors := make([]string, 0, len(result.Errors))
	for _, item := range result.Errors {
		errors = append(errors, item.Error())
	}
	if len(errors) == 0 && err != nil {
		errors = append(errors, err.Error())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"objects": result.Objects,
		"bytes":   result.Bytes,
		"errors":  errors,
	})
}

func (s *Server) handleAPIFilesDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.options.Files == nil {
		writeError(w, http.StatusServiceUnavailable, errText("files unavailable"))
		return
	}
	var req filesDeleteRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.Target = strings.TrimSpace(req.Target)
	if req.Target == "" {
		writeError(w, http.StatusBadRequest, errText("target is required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if err := s.options.Files.Delete(ctx, req.Target, req.Recursive); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleAPIFilesDownload(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.options.Files == nil {
		writeError(w, http.StatusServiceUnavailable, errText("files unavailable"))
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	if target == "" {
		writeError(w, http.StatusBadRequest, errText("target is required"))
		return
	}
	source, rel, err := s.options.Files.Resolve(target)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if source == nil {
		writeError(w, http.StatusBadRequest, errText("target is required"))
		return
	}
	entry, err := source.Stat(r.Context(), rel)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if entry.IsDir {
		writeError(w, http.StatusBadRequest, errText("cannot download a directory"))
		return
	}
	reader, err := source.Open(r.Context(), rel)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	defer reader.Close()

	contentType := "application/octet-stream"
	if detected := mime.TypeByExtension(extensionOf(entry.Name)); detected != "" {
		contentType = detected
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": entry.Name}))
	if entry.Size > 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", entry.Size))
	}
	_, _ = io.Copy(w, reader)
}

func extensionOf(name string) string {
	if index := strings.LastIndex(name, "."); index >= 0 {
		return name[index:]
	}
	return ""
}
