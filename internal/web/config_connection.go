package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/files"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/providers/builtin"
	containerregistry "github.com/SlimaineB/hop/internal/registry"
	"github.com/SlimaineB/hop/internal/servers"
)

const configTestTimeout = 15 * time.Second

type configTestRequest struct {
	Section string         `json:"section"`
	Item    map[string]any `json:"item"`
}

type configTestResult struct {
	OK        bool   `json:"ok"`
	Section   string `json:"section"`
	Target    string `json:"target,omitempty"`
	Message   string `json:"message"`
	Detail    string `json:"detail,omitempty"`
	LatencyMS int64  `json:"latency_ms,omitempty"`
}

func (s *Server) handleAPIConfigTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errors.New("cross-origin config tests are not allowed"))
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("content type must be application/json"))
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxConfigUpload)
	defer body.Close()
	var request configTestRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("decode request: %w", err))
		return
	}
	section := strings.ToLower(strings.TrimSpace(request.Section))
	if section == "" {
		writeError(w, http.StatusBadRequest, errors.New("section is required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), configTestTimeout)
	defer cancel()
	start := time.Now()
	result := s.testConfigItem(ctx, section, request.Item)
	result.Section = section
	result.LatencyMS = time.Since(start).Milliseconds()
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) testConfigItem(ctx context.Context, section string, item map[string]any) configTestResult {
	if item == nil {
		item = map[string]any{}
	}
	switch section {
	case "connections":
		return s.testServerConfig(ctx, item)
	case "servers":
		return s.testServerConfig(ctx, item)
	case "apps":
		return testAppConfig(ctx, item)
	case "shortcuts":
		return testShortcutConfig(ctx, item)
	case "git_repos":
		return testGitPath(ctx, stringOption(item, "name"), true)
	case "git_roots":
		return testGitPath(ctx, stringOption(item, "name"), false)
	case "kubeconfigs":
		return testKubeconfig(ctx, stringOption(item, "name"))
	case "container_registries":
		return testRegistryConfig(ctx, item)
	case "providers":
		return testProviderConfig(ctx, item)
	case "s3_sources":
		return testS3Source(ctx, item)
	case "file_sources":
		return s.testFileSource(ctx, item)
	case "cloud_vms":
		return testCloudProvider(ctx, item)
	default:
		return configTestResult{OK: false, Message: "Connection tests are not available for this section yet."}
	}
}

func (s *Server) testServerConfig(ctx context.Context, item map[string]any) configTestResult {
	var entry config.ServerConfig
	if err := config.DecodeOptionValues(item, &entry); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid server fields: " + err.Error()}
	}
	if strings.TrimSpace(entry.Name) == "" {
		return configTestResult{OK: false, Message: "Name is required before testing."}
	}
	service := s.options.Servers
	if service == nil {
		service = servers.New(s.options.Config)
	}
	check, err := service.CheckConfig(ctx, entry)
	if err != nil {
		return configTestResult{OK: false, Target: entry.Name, Message: err.Error()}
	}
	status := servers.StatusOf(&check)
	parts := make([]string, 0, 4)
	if check.Machine.OK {
		parts = append(parts, "SSH OK")
	} else if check.Machine.Error != "" {
		parts = append(parts, "SSH: "+check.Machine.Error)
	}
	if check.Network.Checked {
		if check.Network.Reachable {
			parts = append(parts, "network OK")
		} else {
			parts = append(parts, "network unreachable")
		}
	}
	if check.Health.URL != "" {
		parts = append(parts, "health "+httpCheckText(check.Health))
	}
	if check.Metrics.URL != "" {
		parts = append(parts, "metrics "+httpCheckText(check.Metrics))
	}
	detail := strings.Join(parts, " · ")
	ok := status.Level == "ok"
	return configTestResult{OK: ok, Target: entry.Name, Message: status.Text, Detail: detail}
}

func httpCheckText(check servers.HTTPCheck) string {
	if check.OK {
		return fmt.Sprintf("%d in %dms", check.StatusCode, check.LatencyMS)
	}
	if check.StatusCode > 0 {
		return fmt.Sprintf("HTTP %d", check.StatusCode)
	}
	if check.Error != "" && check.Error != "not configured" {
		return check.Error
	}
	return "not configured"
}

func testAppConfig(ctx context.Context, item map[string]any) configTestResult {
	var app config.AppConfig
	if err := config.DecodeOptionValues(item, &app); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid app fields: " + err.Error()}
	}
	if strings.EqualFold(strings.TrimSpace(app.HealthType), "tcp") {
		host := strings.TrimSpace(app.Host)
		port := app.Port
		if parsed, err := url.Parse(strings.TrimSpace(app.HealthURL)); err == nil && parsed.Host != "" {
			if value := parsed.Hostname(); value != "" {
				host = value
			}
			if value, err := strconv.Atoi(parsed.Port()); err == nil {
				port = value
			} else if port <= 0 {
				switch strings.ToLower(parsed.Scheme) {
				case "https":
					port = 443
				case "http":
					port = 80
				}
			}
		}
		if host == "" {
			host = "127.0.0.1"
		}
		if port <= 0 {
			return configTestResult{OK: false, Target: app.Name, Message: "Add a port to test the TCP health check."}
		}
		address := net.JoinHostPort(host, strconv.Itoa(port))
		start := time.Now()
		conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", address)
		latency := time.Since(start).Milliseconds()
		if err != nil {
			return configTestResult{OK: false, Target: app.Name, Message: err.Error(), Detail: address, LatencyMS: latency}
		}
		_ = conn.Close()
		return configTestResult{OK: true, Target: app.Name, Message: "TCP port open", Detail: address, LatencyMS: latency}
	}
	target := strings.TrimSpace(app.HealthURL)
	if target == "" && strings.TrimSpace(app.Host) != "" {
		port := app.Port
		if port <= 0 {
			port = 80
		}
		target = "http://" + net.JoinHostPort(strings.TrimSpace(app.Host), strconv.Itoa(port))
	}
	if target == "" {
		return configTestResult{OK: false, Target: app.Name, Message: "Add a health_url or a host to test the app."}
	}
	status, latency, err := requestHTTP(ctx, target)
	if err != nil {
		return configTestResult{OK: false, Target: app.Name, Message: err.Error()}
	}
	ok := appStatusAllowed(status, app.HealthStatus)
	message := fmt.Sprintf("HTTP %d", status)
	if ok {
		message = "Reachable · HTTP " + strconv.Itoa(status)
	}
	return configTestResult{OK: ok, Target: app.Name, Message: message, Detail: target, LatencyMS: latency}
}

func appStatusAllowed(status int, expected config.StatusCodes) bool {
	if len(expected) == 0 {
		return status >= 200 && status < 400
	}
	for _, code := range expected {
		if code == status {
			return true
		}
	}
	return false
}

func testShortcutConfig(ctx context.Context, item map[string]any) configTestResult {
	var shortcut config.ShortcutConfig
	if err := config.DecodeOptionValues(item, &shortcut); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid shortcut fields: " + err.Error()}
	}
	target := strings.TrimSpace(shortcut.URL)
	if target == "" {
		return configTestResult{OK: false, Target: shortcut.Name, Message: "URL is required."}
	}
	status, latency, err := requestHTTP(ctx, target)
	if err != nil {
		return configTestResult{OK: false, Target: shortcut.Name, Message: err.Error()}
	}
	ok := status >= 200 && status < 400
	message := fmt.Sprintf("HTTP %d", status)
	if ok {
		message = "Reachable · HTTP " + strconv.Itoa(status)
	}
	return configTestResult{OK: ok, Target: shortcut.Name, Message: message, Detail: target, LatencyMS: latency}
}

func testGitPath(ctx context.Context, raw string, requireRepo bool) configTestResult {
	path := config.ExpandPath(strings.TrimSpace(raw))
	target := path
	if target == "" {
		return configTestResult{OK: false, Message: "Path is required."}
	}
	info, err := os.Stat(path)
	if err != nil {
		return configTestResult{OK: false, Target: target, Message: err.Error()}
	}
	if !info.IsDir() {
		return configTestResult{OK: false, Target: target, Message: "Path is not a directory."}
	}
	if !requireRepo {
		return configTestResult{OK: true, Target: target, Message: "Directory is readable."}
	}
	command := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--is-inside-work-tree")
	output, err := command.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail == "" {
			detail = err.Error()
		}
		return configTestResult{OK: false, Target: target, Message: "Not a Git repository", Detail: detail}
	}
	branchCommand := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--abbrev-ref", "HEAD")
	branch, _ := branchCommand.Output()
	detail := "Git repository"
	if value := strings.TrimSpace(string(branch)); value != "" && value != "HEAD" {
		detail += " on " + value
	}
	return configTestResult{OK: true, Target: target, Message: "Valid Git repository", Detail: detail}
}

func testKubeconfig(ctx context.Context, raw string) configTestResult {
	path := config.ExpandPath(strings.TrimSpace(raw))
	if path == "" {
		return configTestResult{OK: false, Message: "Path is required."}
	}
	info, err := os.Stat(path)
	if err != nil {
		return configTestResult{OK: false, Target: path, Message: err.Error()}
	}
	if info.IsDir() {
		return configTestResult{OK: false, Target: path, Message: "Path is a directory, not a kubeconfig file."}
	}
	select {
	case <-ctx.Done():
		return configTestResult{OK: false, Target: path, Message: ctx.Err().Error()}
	default:
	}
	contexts, err := kube.ListAllContexts([]string{path})
	if err != nil {
		return configTestResult{OK: false, Target: path, Message: err.Error()}
	}
	if len(contexts) == 0 {
		return configTestResult{OK: false, Target: path, Message: "Kubeconfig has no contexts."}
	}
	names := make([]string, 0, len(contexts))
	for _, item := range contexts {
		names = append(names, item.Name)
	}
	return configTestResult{OK: true, Target: path, Message: fmt.Sprintf("%d context%s", len(contexts), plural(len(contexts))), Detail: strings.Join(names, ", ")}
}

func testRegistryConfig(ctx context.Context, item map[string]any) configTestResult {
	var entry config.RegistryConfig
	if err := config.DecodeOptionValues(item, &entry); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid registry fields: " + err.Error()}
	}
	check, err := containerregistry.Check(ctx, entry)
	if err != nil {
		return configTestResult{OK: false, Target: entry.Name, Message: err.Error()}
	}
	return configTestResult{OK: true, Target: entry.Name, Message: fmt.Sprintf("Registry reachable · HTTP %d", check.StatusCode), Detail: check.Host, LatencyMS: check.LatencyMS}
}

func testProviderConfig(ctx context.Context, item map[string]any) configTestResult {
	var entry config.ProviderConfig
	if err := config.DecodeOptionValues(item, &entry); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid provider fields: " + err.Error()}
	}
	name := stringOption(item, "name")
	if name == "" {
		return configTestResult{OK: false, Message: "Name is required."}
	}
	provider, err := builtin.Registry().Build(name, entry)
	if err != nil {
		return configTestResult{OK: false, Target: name, Message: err.Error()}
	}
	tickets, err := provider.Search(ctx, "", 1)
	if err != nil {
		return configTestResult{OK: false, Target: name, Message: err.Error()}
	}
	return configTestResult{OK: true, Target: name, Message: "Provider API reachable", Detail: fmt.Sprintf("%d recent ticket%s", len(tickets), plural(len(tickets)))}
}

func testS3Source(ctx context.Context, item map[string]any) configTestResult {
	var entry config.S3SourceConfig
	if err := config.DecodeOptionValues(item, &entry); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid S3 fields: " + err.Error()}
	}
	source := files.NewS3Source(entry)
	entries, err := source.List(ctx, "")
	if err != nil {
		return configTestResult{OK: false, Target: entry.Name, Message: err.Error()}
	}
	return configTestResult{OK: true, Target: entry.Name, Message: "S3 endpoint reachable", Detail: fmt.Sprintf("%d object%s visible", len(entries), plural(len(entries)))}
}

func (s *Server) testFileSource(ctx context.Context, item map[string]any) configTestResult {
	var entry config.FileSourceConfig
	if err := config.DecodeOptionValues(item, &entry); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid file source fields: " + err.Error()}
	}
	cfg := &config.Config{Files: config.Files{
		Sources: []config.FileSourceConfig{entry},
		Timeout: config.Duration(8 * time.Second),
	}}
	cfg.Normalize()
	if len(cfg.Files.Sources) == 0 {
		return configTestResult{OK: false, Target: entry.Name, Message: "File source type is missing."}
	}
	normalized := cfg.Files.Sources[0]
	switch normalized.Type {
	case "local", "scp":
	default:
		return configTestResult{OK: false, Target: entry.Name, Message: "Unsupported file source type: " + normalized.Type}
	}
	serverService := s.options.Servers
	if serverService == nil {
		serverService = servers.New(s.options.Config)
	}
	service, err := files.NewFiles(cfg, serverService)
	if err != nil {
		return configTestResult{OK: false, Target: entry.Name, Message: err.Error()}
	}
	entries, err := service.List(ctx, normalized.Name+":")
	if err != nil {
		return configTestResult{OK: false, Target: entry.Name, Message: err.Error()}
	}
	return configTestResult{OK: true, Target: entry.Name, Message: "File source reachable", Detail: fmt.Sprintf("%d entr%s visible", len(entries), pluralY(len(entries)))}
}

func testCloudProvider(ctx context.Context, item map[string]any) configTestResult {
	var entry config.CloudProviderConfig
	if err := config.DecodeOptionValues(item, &entry); err != nil {
		return configTestResult{OK: false, Target: stringOption(item, "name"), Message: "Invalid cloud fields: " + err.Error()}
	}
	if strings.TrimSpace(entry.Type) == "" {
		entry.Type = "ec2"
	}
	timeout := configTestTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}
	count, err := servers.CheckCloudProvider(entry, timeout)
	if err != nil {
		return configTestResult{OK: false, Target: entry.Name, Message: err.Error()}
	}
	return configTestResult{OK: true, Target: entry.Name, Message: "Cloud API reachable", Detail: fmt.Sprintf("%d instance%s visible", count, plural(count))}
}

func requestHTTP(ctx context.Context, target string) (int, int64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, 0, err
	}
	client := &http.Client{Timeout: 8 * time.Second}
	start := time.Now()
	response, err := client.Do(request)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return 0, latency, err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	return response.StatusCode, latency, nil
}

func stringOption(item map[string]any, key string) string {
	if item == nil {
		return ""
	}
	value, ok := item[key]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

func pluralY(count int) string {
	if count == 1 {
		return "y"
	}
	return "ies"
}
