package diag

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/servers"
)

const (
	logTailBytes         = 256 * 1024
	maxEvidence          = 5
	defaultAppLogPattern = `(?i)\b(error|exception|fatal|panic|traceback)\b`
)

func (e *Engine) DiagnoseApp(ctx context.Context, app config.AppConfig) *Report {
	start := time.Now()
	report := NewReport("app", app.Name)
	report.Env = app.Env
	probes := appDiagnosticProbes(app)
	results := make([]ProbeResult, len(probes))
	var wg sync.WaitGroup
	wg.Add(len(probes))
	for index, probe := range probes {
		go func(index int, probe config.AppProbeConfig) {
			defer wg.Done()
			results[index] = e.runAppProbe(ctx, app, probe)
		}(index, probe)
	}
	wg.Wait()
	report.Probes = results
	for _, result := range results {
		if result.OK {
			continue
		}
		detail := result.Error
		if detail == "" {
			detail = "Application probe failed."
		}
		evidence := []string{"app: " + app.Name, "probe: " + result.ID + " (" + result.Type + ")"}
		evidence = append(evidence, result.Evidence...)
		report.Add(Finding{
			ID:       "probe-" + result.ID,
			Severity: result.Severity,
			Title:    result.Title,
			Detail:   detail,
			Evidence: evidence,
			Remedy:   remedyForProbe(app, result.ID),
		})
	}
	e.apply(ctx, report, Target{
		Kind:  "app",
		Name:  app.Name,
		Facts: AppFacts(app, results),
		App:   &app,
	}, nil)
	report.Duration = time.Since(start)
	report = e.finish(report)
	if len(report.Probes) > 0 {
		okCount := 0
		for _, probe := range report.Probes {
			if probe.OK {
				okCount++
			}
		}
		report.Summary = fmt.Sprintf("%d/%d probes passed · %s", okCount, len(report.Probes), report.Summary)
		sort.SliceStable(report.Probes, func(i, j int) bool {
			left, right := severityRank(report.Probes[i].Severity), severityRank(report.Probes[j].Severity)
			if report.Probes[i].OK != report.Probes[j].OK {
				return !report.Probes[i].OK
			}
			if left != right {
				return left < right
			}
			return report.Probes[i].ID < report.Probes[j].ID
		})
	}
	return report
}

func (e *Engine) DiagnoseApps(ctx context.Context, apps []config.AppConfig) []*Report {
	reports := make([]*Report, len(apps))
	var wg sync.WaitGroup
	wg.Add(len(apps))
	for index, app := range apps {
		go func(index int, app config.AppConfig) {
			defer wg.Done()
			reports[index] = e.DiagnoseApp(ctx, app)
		}(index, app)
	}
	wg.Wait()
	return reports
}

func AppFacts(app config.AppConfig, probes []ProbeResult) map[string]any {
	tags := make([]any, 0, len(app.Tags))
	for _, tag := range app.Tags {
		tags = append(tags, tag)
	}
	logPaths := make([]any, 0, len(app.LogFiles()))
	for _, path := range app.LogFiles() {
		logPaths = append(logPaths, path)
	}
	components := make([]any, 0, len(app.Components))
	for _, component := range app.Components {
		componentPaths := make([]any, 0, len(component.LogFiles()))
		for _, path := range component.LogFiles() {
			componentPaths = append(componentPaths, path)
		}
		componentServers := make([]any, 0, len(component.Servers))
		for _, server := range component.Servers {
			componentServers = append(componentServers, server)
		}
		components = append(components, map[string]any{
			"name":          component.Name,
			"title":         component.Title,
			"host":          component.Host,
			"port":          component.Port,
			"health_url":    component.HealthURL,
			"health_type":   component.HealthType,
			"health_status": component.HealthStatus,
			"metrics_url":   component.MetricsURL,
			"log_path":      component.LogPath,
			"log_paths":     componentPaths,
			"servers":       componentServers,
			"kubernetes":    component.Kubernetes,
		})
	}
	facts := map[string]any{
		"app.name":            app.Name,
		"app.title":           app.Title,
		"app.description":     app.Description,
		"app.env":             app.Env,
		"app.host":            app.Host,
		"app.server":          app.Server,
		"app.port":            app.Port,
		"app.health_url":      app.HealthURL,
		"app.health_type":     app.HealthType,
		"app.health_status":   app.HealthStatus,
		"app.metrics_url":     app.MetricsURL,
		"app.log_path":        app.LogPath,
		"app.log_paths":       logPaths,
		"app.log_pattern":     app.LogPattern,
		"app.log_keywords":    app.LogKeywords,
		"app.tags":            tags,
		"app.probe_count":     len(probes),
		"app.components":      components,
		"app.component_count": len(app.Components),
	}
	probeMap := map[string]any{}
	failed := []any{}
	ok := []any{}
	critical, warning := 0, 0
	for _, probe := range probes {
		probeMap[probe.ID] = map[string]any{
			"id":          probe.ID,
			"title":       probe.Title,
			"type":        probe.Type,
			"ok":          probe.OK,
			"severity":    string(probe.Severity),
			"summary":     probe.Summary,
			"error":       probe.Error,
			"duration_ms": float64(probe.Duration) / float64(time.Millisecond),
		}
		if probe.OK {
			ok = append(ok, probe.ID)
			continue
		}
		failed = append(failed, probe.ID)
		switch probe.Severity {
		case SeverityCritical:
			critical++
		case SeverityWarning:
			warning++
		}
	}
	facts["app.probes"] = probeMap
	facts["app.failed_probes"] = failed
	facts["app.ok_probes"] = ok
	facts["app.failed_probe_count"] = len(failed)
	facts["app.critical_probe_count"] = critical
	facts["app.warning_probe_count"] = warning
	return facts
}

func appDiagnosticProbes(app config.AppConfig) []config.AppProbeConfig {
	probes := append([]config.AppProbeConfig(nil), app.Probes...)
	existing := map[string]bool{}
	for _, probe := range probes {
		existing[strings.ToLower(probe.ID)] = true
	}
	add := func(probe config.AppProbeConfig) {
		if probe.ID == "" || existing[strings.ToLower(probe.ID)] {
			return
		}
		existing[strings.ToLower(probe.ID)] = true
		probes = append(probes, probe)
	}
	type probeTarget struct {
		prefix       string
		label        string
		server       string
		host         string
		port         int
		healthURL    string
		healthType   string
		healthStatus config.StatusCodes
		metricsURL   string
		logFiles     []string
		pattern      string
		since        config.Duration
		timeout      config.Duration
	}
	addTarget := func(target probeTarget) {
		if target.timeout.Get() <= 0 {
			target.timeout = config.Duration(3 * time.Second)
		}
		title := func(value string) string {
			if target.label == "" {
				return value
			}
			return target.label + " " + value
		}
		healthHost, healthPort := target.host, target.port
		if target.healthType == "tcp" {
			healthHost, healthPort = healthTCPAddress(target.host, target.port, target.healthURL)
			if healthPort > 0 {
				add(config.AppProbeConfig{
					ID:       target.prefix + "health",
					Title:    title("health port"),
					Type:     "tcp",
					Severity: "critical",
					Server:   target.server,
					Host:     healthHost,
					Port:     healthPort,
					Timeout:  target.timeout,
					Remedy:   "Check that the process is listening on the health port and that no firewall blocks it.",
				})
			}
		} else if target.healthURL != "" {
			add(config.AppProbeConfig{
				ID:       target.prefix + "health",
				Title:    title("health endpoint"),
				Type:     "http",
				Severity: "critical",
				Server:   target.server,
				URL:      target.healthURL,
				Timeout:  target.timeout,
				Expect:   config.DiagnosticExpect{StatusCodes: target.healthStatus},
				Remedy:   "Check the service process, its dependencies and the health endpoint logs.",
			})
		}
		if target.metricsURL != "" {
			add(config.AppProbeConfig{
				ID:       target.prefix + "metrics",
				Title:    title("metrics endpoint"),
				Type:     "http",
				Severity: "warning",
				Server:   target.server,
				URL:      target.metricsURL,
				Timeout:  target.timeout,
				Remedy:   "Check the metrics exporter or instrumentation endpoint.",
			})
		}
		healthCoversPort := target.healthType == "tcp" && healthPort == target.port && healthHost == target.host
		if target.port > 0 && !healthCoversPort {
			add(config.AppProbeConfig{
				ID:       target.prefix + "port",
				Title:    title(fmt.Sprintf("TCP port %d", target.port)),
				Type:     "tcp",
				Severity: "critical",
				Server:   target.server,
				Host:     target.host,
				Port:     target.port,
				Timeout:  target.timeout,
				Remedy:   "Check that the application is listening and that no firewall blocks the port.",
			})
		}
		logTitle := "Application logs"
		if target.label != "" {
			logTitle = target.label + " logs"
		}
		for i, path := range target.logFiles {
			id := target.prefix + "logs"
			itemTitle := logTitle
			if i > 0 {
				id = fmt.Sprintf("%slogs-%d", target.prefix, i+1)
				itemTitle = fmt.Sprintf("%s %d", logTitle, i+1)
			}
			add(config.AppProbeConfig{
				ID:       id,
				Title:    itemTitle,
				Type:     "log",
				Severity: "warning",
				Server:   target.server,
				Path:     path,
				Pattern:  target.pattern,
				Since:    target.since,
				Timeout:  target.timeout,
				Remedy:   "Inspect the matching log lines and fix the underlying errors.",
			})
		}
	}
	addTarget(probeTarget{
		server:       app.Server,
		host:         app.Host,
		port:         app.Port,
		healthURL:    app.HealthURL,
		healthType:   app.HealthType,
		healthStatus: app.HealthStatus,
		metricsURL:   app.MetricsURL,
		logFiles:     app.LogFiles(),
		pattern:      app.LogPatternWithKeywords(),
		since:        app.LogSince,
		timeout:      app.Timeout,
	})
	for _, component := range app.Components {
		prefix := componentProbePrefix(component.Name)
		for _, probe := range component.Probes {
			probe.ID = prefix + probe.ID
			probe.Title = componentProbeTitle(component, probe.Title)
			add(probe)
		}
		addTarget(probeTarget{
			prefix:       prefix,
			label:        component.Title,
			server:       component.Server,
			host:         component.Host,
			port:         component.Port,
			healthURL:    component.HealthURL,
			healthType:   component.HealthType,
			healthStatus: component.HealthStatus,
			metricsURL:   component.MetricsURL,
			logFiles:     component.LogFiles(),
			pattern:      component.LogPatternWithKeywords(),
			since:        component.LogSince,
			timeout:      component.Timeout,
		})
	}
	return probes
}

func healthTCPAddress(host string, port int, rawURL string) (string, int) {
	if parsed, err := url.Parse(strings.TrimSpace(rawURL)); err == nil && parsed.Host != "" {
		if value := parsed.Hostname(); value != "" {
			host = value
		}
		if value, err := strconv.Atoi(parsed.Port()); err == nil {
			port = value
		} else if port == 0 {
			switch strings.ToLower(parsed.Scheme) {
			case "https":
				port = 443
			case "http":
				port = 80
			}
		}
	}
	if strings.TrimSpace(host) == "" {
		host = "127.0.0.1"
	}
	return host, port
}

func componentProbePrefix(name string) string {
	var builder strings.Builder
	for _, char := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			builder.WriteRune(char)
		default:
			builder.WriteByte('-')
		}
	}
	prefix := strings.Trim(builder.String(), "-")
	if prefix == "" {
		prefix = "component"
	}
	return prefix + "-"
}

func componentProbeTitle(component config.AppComponentConfig, title string) string {
	label := strings.TrimSpace(component.Title)
	if label == "" {
		label = component.Name
	}
	if title == "" {
		return label
	}
	if label == "" {
		return title
	}
	return label + " · " + title
}

func (e *Engine) runAppProbe(ctx context.Context, app config.AppConfig, probe config.AppProbeConfig) ProbeResult {
	if config.IsLocalServer(probe.Server) {
		return runAppProbe(ctx, app, probe)
	}
	result := ProbeResult{
		ID:       probe.ID,
		Title:    probe.Title,
		Type:     probe.Type,
		Severity: severityFromConfig(probe.Severity),
	}
	start := time.Now()
	timeout := probe.Timeout.Get()
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if e.remote == nil {
		result.Error = "server " + probe.Server + " is configured but no SSH runner is available"
		return result
	}
	server, err := e.remote.Find(probe.Server)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	switch probe.Type {
	case "http", "https":
		runRemoteHTTPProbe(probeCtx, probe, *server, e.remote, &result)
	case "tcp":
		runRemoteTCPProbe(probeCtx, probe, *server, e.remote, &result)
	case "log":
		runRemoteLogProbe(probeCtx, probe, *server, e.remote, &result)
	case "command":
		runRemoteCommandProbe(probeCtx, probe, *server, e.remote, &result)
	default:
		result.Error = "unsupported probe type " + probe.Type
	}
	result.Duration = time.Since(start)
	if result.Error != "" {
		result.OK = false
	}
	return result
}

func runAppProbe(ctx context.Context, app config.AppConfig, probe config.AppProbeConfig) ProbeResult {
	start := time.Now()
	result := ProbeResult{
		ID:       probe.ID,
		Title:    probe.Title,
		Type:     probe.Type,
		Severity: severityFromConfig(probe.Severity),
	}
	timeout := probe.Timeout.Get()
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch probe.Type {
	case "http", "https":
		runHTTPProbe(probeCtx, probe, &result)
	case "tcp":
		runTCPProbe(probeCtx, probe, &result)
	case "log":
		runLogProbe(probeCtx, probe, &result)
	case "command":
		runCommandProbe(probeCtx, probe, &result)
	default:
		result.Error = "unsupported probe type " + probe.Type
	}
	result.Duration = time.Since(start)
	if result.Error != "" {
		result.OK = false
	}
	return result
}

func runHTTPProbe(ctx context.Context, probe config.AppProbeConfig, result *ProbeResult) {
	client := &http.Client{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probe.URL, nil)
	if err != nil {
		result.Error = err.Error()
		return
	}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		result.Error = err.Error()
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	result.Summary = fmt.Sprintf("HTTP %d in %s", resp.StatusCode, latency.Round(time.Millisecond))
	if !httpStatusAllowed(resp.StatusCode, probe.Expect.StatusCodes) {
		result.Error = fmt.Sprintf("unexpected HTTP status %d (want %s)", resp.StatusCode, expectedStatusText(probe.Expect.StatusCodes))
		if text := strings.TrimSpace(string(body)); text != "" {
			result.Evidence = append(result.Evidence, "body: "+truncate(text, 400))
		}
		return
	}
	result.OK = true
}

func httpStatusAllowed(code int, expected config.StatusCodes) bool {
	if len(expected) == 0 {
		return code >= 200 && code < 400
	}
	for _, value := range expected {
		if value == code {
			return true
		}
	}
	return false
}

func expectedStatusText(codes config.StatusCodes) string {
	if len(codes) == 0 {
		return "200-399"
	}
	values := make([]string, 0, len(codes))
	for _, code := range codes {
		values = append(values, strconv.Itoa(code))
	}
	return strings.Join(values, ",")
}

func runTCPProbe(ctx context.Context, probe config.AppProbeConfig, result *ProbeResult) {
	host := probe.Host
	if host == "" {
		host = "127.0.0.1"
	}
	address := net.JoinHostPort(host, strconv.Itoa(probe.Port))
	start := time.Now()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	latency := time.Since(start)
	if err != nil {
		result.Error = err.Error()
		return
	}
	_ = conn.Close()
	result.OK = true
	result.Summary = fmt.Sprintf("TCP %s open in %s", address, latency.Round(time.Millisecond))
}

func runLogProbe(ctx context.Context, probe config.AppProbeConfig, result *ProbeResult) {
	if probe.Path == "" {
		result.Error = "log path is empty"
		return
	}
	pattern := probe.Pattern
	if pattern == "" {
		pattern = defaultAppLogPattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		result.Error = "invalid log pattern: " + err.Error()
		return
	}
	files, err := config.ExpandLogFiles([]string{probe.Path})
	if err != nil {
		result.Error = err.Error()
		return
	}
	if len(files) == 0 {
		result.Error = fmt.Sprintf("no log file matches %s", probe.Path)
		return
	}
	glob := config.LogPathHasGlob(probe.Path)
	fatalRe := regexp.MustCompile(`(?i)\b(fatal|panic|segfault|out of memory|oom)\b`)
	cutoff := time.Time{}
	if since := probe.Since.Get(); since > 0 {
		cutoff = time.Now().Add(-since)
	}
	matches := []string{}
	matchCount := 0
	matchedFiles := 0
	scanned := 0
	readErrors := []string{}
	for _, path := range files {
		count, err := scanLogFile(ctx, path, re, fatalRe, cutoff, len(files) > 1, &matches, result)
		if err != nil {
			if !glob {
				result.Error = err.Error()
				return
			}
			readErrors = append(readErrors, filepath.Base(path)+": "+err.Error())
			continue
		}
		scanned++
		matchCount += count
		if count > 0 {
			matchedFiles++
		}
	}
	if scanned == 0 {
		if len(readErrors) > 0 {
			result.Error = strings.Join(readErrors, "; ")
			return
		}
		result.Error = "no readable log file"
		return
	}
	summary := logMatchSummary(matchCount, matchedFiles)
	result.Summary = summary
	if matchCount == 0 {
		result.OK = true
		result.Summary = "no matching log line"
		return
	}
	result.Error = summary
	result.Evidence = matches
}

func scanLogFile(ctx context.Context, path string, re, fatalRe *regexp.Regexp, cutoff time.Time, label bool, matches *[]string, result *ProbeResult) (int, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	offset := info.Size() - logTailBytes
	if offset < 0 {
		offset = 0
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}
	matchCount := 0
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return matchCount, err
		}
		line := strings.TrimSpace(scanner.Text())
		if !cutoff.IsZero() {
			if stamp, ok := logLineTime(line); ok && stamp.Before(cutoff) {
				continue
			}
		}
		if !re.MatchString(line) {
			continue
		}
		matchCount++
		if len(*matches) < maxEvidence {
			evidence := line
			if label {
				evidence = filepath.Base(path) + ": " + line
			}
			*matches = append(*matches, truncate(evidence, 400))
		}
		if fatalRe.MatchString(line) {
			result.Severity = SeverityCritical
		}
	}
	if err := scanner.Err(); err != nil {
		return matchCount, err
	}
	return matchCount, nil
}

func logMatchSummary(count, files int) string {
	noun := "lines"
	if count == 1 {
		noun = "line"
	}
	if files > 1 {
		return fmt.Sprintf("%d matching log %s across %d files", count, noun, files)
	}
	return fmt.Sprintf("%d matching log %s", count, noun)
}

func remoteShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func runRemoteHTTPProbe(ctx context.Context, probe config.AppProbeConfig, server servers.Server, runner RemoteRunner, result *ProbeResult) {
	if strings.TrimSpace(probe.URL) == "" {
		result.Error = "http probe URL is empty"
		return
	}
	start := time.Now()
	timeout := probe.Timeout.Get()
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	seconds := int(timeout.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	const marker = "__HOP_HTTP_META__"
	command := fmt.Sprintf("curl -sS --max-time %d -w '\n%s%%{http_code} %%{time_total}' %s", seconds, marker, remoteShellQuote(probe.URL))
	output, err := runner.RunCommand(ctx, server, command)
	if err != nil {
		result.Error = err.Error()
		return
	}
	index := strings.LastIndex(output.Stdout, marker)
	if index < 0 {
		detail := strings.TrimSpace(output.Stderr)
		if detail == "" {
			detail = strings.TrimSpace(output.Stdout)
		}
		if detail == "" {
			detail = fmt.Sprintf("remote curl exited %d", output.ExitCode)
		}
		result.Error = detail
		return
	}
	body := strings.TrimSpace(strings.TrimSuffix(output.Stdout[:index], "\n"))
	meta := strings.Fields(strings.TrimSpace(output.Stdout[index+len(marker):]))
	if len(meta) == 0 {
		result.Error = "remote curl returned no HTTP status"
		return
	}
	code, err := strconv.Atoi(meta[0])
	if err != nil || code == 0 {
		detail := strings.TrimSpace(output.Stderr)
		if detail == "" {
			detail = "remote curl could not reach " + probe.URL
		}
		result.Error = detail
		return
	}
	latency := time.Since(start)
	if len(meta) > 1 {
		if seconds, err := strconv.ParseFloat(meta[1], 64); err == nil && seconds >= 0 {
			latency = time.Duration(seconds * float64(time.Second))
		}
	}
	result.Summary = fmt.Sprintf("HTTP %d from %s in %s", code, server.Name, latency.Round(time.Millisecond))
	if !httpStatusAllowed(code, probe.Expect.StatusCodes) {
		result.Error = fmt.Sprintf("unexpected HTTP status %d from %s (want %s)", code, server.Name, expectedStatusText(probe.Expect.StatusCodes))
		if body != "" {
			result.Evidence = append(result.Evidence, "body: "+truncate(body, 400))
		}
		return
	}
	result.OK = true
}

func runRemoteTCPProbe(ctx context.Context, probe config.AppProbeConfig, server servers.Server, runner RemoteRunner, result *ProbeResult) {
	host := strings.TrimSpace(probe.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := probe.Port
	if port <= 0 {
		result.Error = "tcp probe port is empty"
		return
	}
	timeout := probe.Timeout.Get()
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	seconds := int(timeout.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	address := net.JoinHostPort(host, strconv.Itoa(port))
	command := fmt.Sprintf("if command -v nc >/dev/null 2>&1; then nc -z -w %d %s %d; else bash -c 'exec 3<>/dev/tcp/%s/%d'; fi",
		seconds, remoteShellQuote(host), port, host, port)
	start := time.Now()
	output, err := runner.RunCommand(ctx, server, command)
	if err != nil {
		result.Error = err.Error()
		return
	}
	if output.ExitCode != 0 {
		detail := strings.TrimSpace(output.Stderr)
		if detail == "" {
			detail = fmt.Sprintf("TCP %s closed from %s", address, server.Name)
		}
		result.Error = detail
		return
	}
	result.OK = true
	result.Summary = fmt.Sprintf("TCP %s open from %s in %s", address, server.Name, time.Since(start).Round(time.Millisecond))
}

func runRemoteLogProbe(ctx context.Context, probe config.AppProbeConfig, server servers.Server, runner RemoteRunner, result *ProbeResult) {
	if strings.TrimSpace(probe.Path) == "" {
		result.Error = "log path is empty"
		return
	}
	pattern := probe.Pattern
	if pattern == "" {
		pattern = defaultAppLogPattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		result.Error = "invalid log pattern: " + err.Error()
		return
	}
	fatalRe := regexp.MustCompile(`(?i)\b(fatal|panic|segfault|out of memory|oom)\b`)
	cutoff := time.Time{}
	if since := probe.Since.Get(); since > 0 {
		cutoff = time.Now().Add(-since)
	}
	const marker = "__HOP_FILE__"
	command := fmt.Sprintf(`sh -c 'for f in %s; do if [ -f "$f" ]; then printf "\n%s%%s\n" "$f"; tail -c %d -- "$f"; fi; done'`, probe.Path, marker, logTailBytes)
	output, err := runner.RunCommand(ctx, server, command)
	if err != nil {
		result.Error = err.Error()
		return
	}
	filesSeen := 0
	currentFile := ""
	matchCount := 0
	matchedFiles := map[string]bool{}
	matches := make([]string, 0, maxEvidence)
	scanner := bufio.NewScanner(strings.NewReader(output.Stdout))
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, marker) {
			currentFile = strings.TrimPrefix(line, marker)
			filesSeen++
			continue
		}
		if !cutoff.IsZero() {
			if stamp, ok := logLineTime(line); ok && stamp.Before(cutoff) {
				continue
			}
		}
		if !re.MatchString(line) {
			continue
		}
		matchCount++
		if currentFile != "" {
			matchedFiles[currentFile] = true
		}
		if len(matches) < maxEvidence {
			evidence := line
			if currentFile != "" {
				evidence = filepath.Base(currentFile) + ": " + line
			}
			matches = append(matches, truncate(evidence, 400))
		}
		if fatalRe.MatchString(line) {
			result.Severity = SeverityCritical
		}
	}
	if err := scanner.Err(); err != nil {
		result.Error = err.Error()
		return
	}
	if filesSeen == 0 {
		detail := strings.TrimSpace(output.Stderr)
		if detail != "" {
			result.Error = detail
			return
		}
		result.Error = fmt.Sprintf("no log file matches %s on %s", probe.Path, server.Name)
		return
	}
	result.Summary = logMatchSummary(matchCount, len(matchedFiles))
	if matchCount == 0 {
		result.OK = true
		result.Summary = "no matching log line"
		return
	}
	result.Error = result.Summary
	result.Evidence = matches
}

func runRemoteCommandProbe(ctx context.Context, probe config.AppProbeConfig, server servers.Server, runner RemoteRunner, result *ProbeResult) {
	start := time.Now()
	output, err := runner.RunCommand(ctx, server, probe.Command)
	latency := time.Since(start)
	if err != nil {
		result.Error = err.Error()
		return
	}
	commandResult := servers.CommandResult{Stdout: output.Stdout, Stderr: output.Stderr, ExitCode: output.ExitCode}
	var stdoutMatch *regexp.Regexp
	if probe.Expect.StdoutMatches != "" {
		re, err := regexp.Compile(probe.Expect.StdoutMatches)
		if err != nil {
			result.Error = "invalid stdout_matches: " + err.Error()
			return
		}
		stdoutMatch = re
	}
	failures := commandFailures(probe.Expect, commandResult, stdoutMatch)
	result.Summary = fmt.Sprintf("command exit %d from %s in %s", commandResult.ExitCode, server.Name, latency.Round(time.Millisecond))
	if len(failures) > 0 {
		result.Error = strings.Join(failures, "; ")
		result.Evidence = append(result.Evidence, commandEvidence(commandResult)...)
		return
	}
	result.OK = true
}

func runCommandProbe(ctx context.Context, probe config.AppProbeConfig, result *ProbeResult) {
	cmd := exec.CommandContext(ctx, "sh", "-c", probe.Command)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	start := time.Now()
	err := cmd.Run()
	latency := time.Since(start)
	commandResult := servers.CommandResult{Stdout: strings.TrimSpace(stdout.String()), Stderr: strings.TrimSpace(stderr.String())}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			commandResult.ExitCode = exitErr.ExitCode()
			if commandResult.ExitCode < 0 {
				commandResult.ExitCode = 1
			}
		} else {
			result.Error = err.Error()
			return
		}
	}
	var stdoutMatch *regexp.Regexp
	if probe.Expect.StdoutMatches != "" {
		re, err := regexp.Compile(probe.Expect.StdoutMatches)
		if err != nil {
			result.Error = "invalid stdout_matches: " + err.Error()
			return
		}
		stdoutMatch = re
	}
	failures := commandFailures(probe.Expect, commandResult, stdoutMatch)
	result.Summary = fmt.Sprintf("command exit %d in %s", commandResult.ExitCode, latency.Round(time.Millisecond))
	if len(failures) > 0 {
		result.Error = strings.Join(failures, "; ")
		result.Evidence = append(result.Evidence, commandEvidence(commandResult)...)
		return
	}
	result.OK = true
}

func logLineTime(line string) (time.Time, bool) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return time.Time{}, false
	}
	candidates := []string{strings.Trim(fields[0], "[]")}
	if len(fields) > 1 {
		candidates = append(candidates, fields[0]+" "+fields[1])
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999",
		"2006-01-02T15:04:05",
		"2006/01/02 15:04:05",
	}
	for _, candidate := range candidates {
		for _, layout := range layouts {
			if stamp, err := time.Parse(layout, candidate); err == nil {
				return stamp, true
			}
		}
	}
	return time.Time{}, false
}

func remedyForProbe(app config.AppConfig, id string) string {
	for _, probe := range app.Probes {
		if strings.EqualFold(probe.ID, id) {
			return probe.Remedy
		}
	}
	for _, component := range app.Components {
		prefix := componentProbePrefix(component.Name)
		for _, probe := range component.Probes {
			if strings.EqualFold(prefix+probe.ID, id) {
				return probe.Remedy
			}
		}
	}
	return ""
}
