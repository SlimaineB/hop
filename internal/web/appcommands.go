package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/config"
)

const defaultAppCommandTimeout = 5 * time.Minute

type appCommandRequest struct {
	App   string `json:"app"`
	Index int    `json:"index"`
}

type appCommandStream struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	flusher http.Flusher
}

func (s *appCommandStream) writeEvent(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.w.Write(data); err != nil {
		return err
	}
	if s.flusher != nil {
		s.flusher.Flush()
	}
	return nil
}

func (s *appCommandStream) event(value any) {
	_ = s.writeEvent(value)
}

func (s *appCommandStream) Write(data []byte) (int, error) {
	if err := s.writeEvent(map[string]string{"type": "output", "data": string(data)}); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (s *Server) handleAPIAppCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errText("cross-origin app commands are not allowed"))
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errText("content type must be application/json"))
		return
	}

	body := http.MaxBytesReader(w, r.Body, 1<<20)
	defer body.Close()
	var request appCommandRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	appConfig, ok := s.findApp(request.App)
	if !ok {
		writeError(w, http.StatusNotFound, errText("app not found"))
		return
	}
	if request.Index < 0 || request.Index >= len(appConfig.Commands) {
		writeError(w, http.StatusNotFound, errText("command not found"))
		return
	}
	command := appConfig.Commands[request.Index]
	if strings.TrimSpace(command.Command) == "" {
		writeError(w, http.StatusBadRequest, errText("command is empty"))
		return
	}

	s.streamCommand(w, r, command.Name, command.Command, command.Server, command.Timeout.Get())
}

func (s *Server) streamCommand(w http.ResponseWriter, r *http.Request, name, command, server string, timeout time.Duration) {
	if timeout <= 0 {
		timeout = defaultAppCommandTimeout
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	var cmd *exec.Cmd
	if config.IsLocalServer(server) {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	} else {
		if s.options.Servers == nil {
			writeError(w, http.StatusBadGateway, errText("server SSH runner is not available"))
			return
		}
		invocation, err := s.options.Servers.SSHInvocation(ctx, server, command)
		if err != nil {
			writeError(w, http.StatusBadGateway, err)
			return
		}
		cmd = exec.CommandContext(ctx, invocation.Program, invocation.Args...)
		if len(invocation.Env) > 0 {
			cmd.Env = invocation.Env
		}
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	stream := &appCommandStream{w: w}
	if flusher, ok := w.(http.Flusher); ok {
		stream.flusher = flusher
	}
	stream.event(map[string]any{
		"type":    "start",
		"name":    name,
		"command": command,
		"server":  server,
		"timeout": timeout.String(),
	})
	configureAppCommand(cmd)
	cmd.Stdout = stream
	cmd.Stderr = stream
	err := cmd.Run()

	code := 0
	message := ""
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		code = -1
		message = fmt.Sprintf("timed out after %s", timeout)
	case ctx.Err() == context.Canceled:
		code = -1
		message = "stopped"
	case err != nil:
		code = -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
			message = exitErr.Error()
		} else {
			message = err.Error()
		}
	}
	stream.event(map[string]any{"type": "exit", "code": code, "error": message})
}
