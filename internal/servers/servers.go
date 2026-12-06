package servers

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/search"
	"github.com/SlimaineB/hop/internal/secret"
)

type Server struct {
	Name            string   `json:"name"`
	Connection      string   `json:"connection,omitempty"`
	SSH             string   `json:"ssh,omitempty"`
	Host            string   `json:"host,omitempty"`
	User            string   `json:"user,omitempty"`
	Port            int      `json:"port,omitempty"`
	ProxyJump       string   `json:"proxy_jump,omitempty"`
	SSHConfig       string   `json:"ssh_config,omitempty"`
	IdentityFile    string   `json:"identity_file,omitempty"`
	Env             string   `json:"env,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	MetricsURL      string   `json:"metrics_url,omitempty"`
	MetricsDisabled bool     `json:"metrics_disabled,omitempty"`
	HealthURL       string   `json:"health_url,omitempty"`
	SSHChecks       bool     `json:"ssh_checks"`
	NetworkChecks   bool     `json:"network_checks"`
	CheckPorts      []int    `json:"check_ports,omitempty"`
	Source          string   `json:"source,omitempty"`

	passwordSpec config.ConnectionConfig
	tokenSpec    config.ConnectionConfig
}

type Invocation struct {
	Program string
	Args    []string
	Env     []string
}

type Hit struct {
	Server     Server         `json:"server"`
	SSHCommand string         `json:"ssh_command,omitempty"`
	Score      float64        `json:"score"`
	Percent    int            `json:"percent"`
	Matches    []search.Match `json:"matches,omitempty"`
	Reasons    []string       `json:"reasons,omitempty"`
}

type Service struct {
	cfg          *config.Config
	sshPath      string
	identityPath string

	mu          sync.RWMutex
	snapshot    []Server
	snapshotSet bool
}

func New(cfg *config.Config) *Service {
	if cfg == nil {
		cfg = config.Default()
	}
	return &Service{cfg: cfg, sshPath: sshConfigPath(cfg), identityPath: cfg.IdentityFile}
}

func sshConfigPath(cfg *config.Config) string {
	path := cfg.SSHConfig
	if path == "" {
		path = cfg.Imports.SSH.Config
	}
	if path == "" {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, ".ssh", "config")
		}
	}
	return path
}

func (s *Service) Config() *config.Config {
	return s.cfg
}

func (s *Service) List() ([]Server, error) {
	type serverEntry struct {
		server   Server
		explicit bool
	}
	entries := map[string]serverEntry{}
	ssh := loadSSHConfig(s.sshPath)
	sshConfigs := map[string]*sshConfig{s.sshPath: ssh}
	configFor := func(entry config.ServerConfig) *sshConfig {
		if entry.SSHConfig == "" || entry.SSHConfig == s.sshPath {
			return ssh
		}
		if cached, ok := sshConfigs[entry.SSHConfig]; ok {
			return cached
		}
		loaded := loadSSHConfig(entry.SSHConfig)
		sshConfigs[entry.SSHConfig] = loaded
		return loaded
	}
	for _, alias := range ssh.aliases {
		if !s.cfg.Imports.SSH.Allows(alias) {
			continue
		}
		server := serverFromSSH(alias, ssh.resolve(alias))
		server.Source = "ssh"
		entries[strings.ToLower(server.Name)] = serverEntry{server: server}
	}
	cloud, err := s.cloudServers()
	if err != nil {
		return nil, err
	}
	for _, server := range cloud {
		entries[strings.ToLower(server.Name)] = serverEntry{server: server}
	}
	for i := range s.cfg.Servers {
		entry := s.cfg.Servers[i]
		server, err := s.serverFromConfig(entry, configFor(entry))
		if err != nil {
			return nil, err
		}
		entries[strings.ToLower(server.Name)] = serverEntry{server: server, explicit: true}
	}
	for _, connection := range s.cfg.Connections {
		key := strings.ToLower(connection.Name)
		if _, ok := entries[key]; ok {
			continue
		}
		entries[key] = serverEntry{server: s.serverFromConnection(connection), explicit: true}
	}
	out := make([]Server, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.server)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (s *Service) serverFromConfig(entry config.ServerConfig, ssh *sshConfig) (Server, error) {
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		return Server{}, fmt.Errorf("server entry without a name")
	}
	server := Server{
		Name:            name,
		SSH:             strings.TrimSpace(entry.SSH),
		Host:            strings.TrimSpace(entry.Host),
		User:            strings.TrimSpace(entry.User),
		Port:            entry.Port,
		ProxyJump:       strings.TrimSpace(entry.ProxyJump),
		SSHConfig:       strings.TrimSpace(entry.SSHConfig),
		IdentityFile:    strings.TrimSpace(entry.IdentityFile),
		Env:             strings.TrimSpace(entry.Env),
		Tags:            entry.Tags,
		MetricsURL:      strings.TrimSpace(entry.MetricsURL),
		MetricsDisabled: entry.DisableMetrics,
		HealthURL:       strings.TrimSpace(entry.HealthURL),
		CheckPorts:      normalizePorts(entry.CheckPorts),
		Source:          "config",
	}
	if server.SSH == "" && server.Host == "" {
		server.SSH = name
	}
	resolveSSH(&server, ssh)
	if server.Env == "" {
		server.Env = config.InferEnv(strings.Join([]string{server.Name, server.Host, strings.Join(server.Tags, " ")}, " "))
	}
	server.Tags = mergeTags(server.Tags, aliasTokens(server.Name, server.SSH))
	server.SSHChecks = entry.SSHChecks == nil || *entry.SSHChecks
	server.NetworkChecks = entry.NetworkChecks == nil || *entry.NetworkChecks
	if server.MetricsDisabled {
		server.MetricsURL = ""
	} else {
		server.MetricsURL = defaultMetricsURL(server)
	}
	return server, nil
}

func (s *Service) serverFromConnection(connection config.ConnectionConfig) Server {
	server := Server{
		Name:          connection.Name,
		Connection:    connection.Name,
		SSH:           connection.SSH,
		Host:          connection.Host,
		User:          connection.User,
		Port:          connection.Port,
		ProxyJump:     connection.ProxyJump,
		SSHConfig:     connection.SSHConfig,
		IdentityFile:  connection.IdentityFile,
		Env:           connection.Env,
		Source:        "connection",
		SSHChecks:     true,
		NetworkChecks: true,
		passwordSpec:  connection,
		tokenSpec:     connection,
	}
	if server.SSH == "" && server.Host == "" {
		server.SSH = server.Name
	}
	path := strings.TrimSpace(connection.SSHConfig)
	if path == "" {
		path = s.sshPath
	}
	var ssh *sshConfig
	if path != "" {
		ssh = loadSSHConfig(path)
	}
	resolveSSH(&server, ssh)
	if server.Env == "" {
		server.Env = config.InferEnv(strings.Join([]string{server.Name, server.Host}, " "))
	}
	server.Tags = mergeTags(nil, aliasTokens(server.Name))
	server.MetricsURL = defaultMetricsURL(server)
	return server
}

func serverFromSSH(alias string, options map[string]string) Server {
	server := Server{
		Name:      alias,
		SSH:       alias,
		Host:      options["hostname"],
		User:      options["user"],
		ProxyJump: options["proxyjump"],
		Source:    "ssh",
	}
	if server.Host == "" {
		server.Host = alias
	}
	server.Port = parsePort(options["port"])
	resolveSSH(&server, nil)
	server.Env = config.InferEnv(strings.Join([]string{server.Name, server.Host, strings.Join(server.Tags, " ")}, " "))
	server.Tags = mergeTags(nil, aliasTokens(server.Name))
	server.SSHChecks = true
	server.NetworkChecks = true
	server.MetricsURL = defaultMetricsURL(server)
	return server
}

func resolveSSH(server *Server, ssh *sshConfig) {
	target := server.SSH
	if target == "" {
		target = server.Name
	}
	if ssh != nil {
		options := ssh.resolve(target)
		if server.Host == "" {
			server.Host = options["hostname"]
		}
		if server.User == "" {
			server.User = options["user"]
		}
		if server.Port == 0 {
			server.Port = parsePort(options["port"])
		}
		if server.ProxyJump == "" {
			server.ProxyJump = options["proxyjump"]
		}
	}
	if server.Host == "" {
		server.Host = target
	}
	if server.Port == 0 {
		server.Port = 22
	}
}

func normalizePorts(values []int) []int {
	out := make([]int, 0, len(values))
	seen := map[int]bool{}
	for _, port := range values {
		if port < 1 || port > 65535 || seen[port] {
			continue
		}
		seen[port] = true
		out = append(out, port)
	}
	return out
}

func parsePort(value string) int {
	port, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || port <= 0 || port > 65535 {
		return 0
	}
	return port
}

func defaultMetricsURL(server Server) string {
	if server.MetricsURL != "" {
		return server.MetricsURL
	}
	host := server.Host
	if host == "" {
		host = server.Name
	}
	return "http://" + net.JoinHostPort(host, "9100") + "/metrics"
}

func mergeTags(explicit, derived []string) []string {
	out := make([]string, 0, len(explicit)+len(derived))
	seen := map[string]bool{}
	for _, value := range append(append([]string{}, explicit...), derived...) {
		for _, tag := range strings.Split(value, ",") {
			tag = strings.ToLower(strings.TrimSpace(tag))
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out
}

func aliasTokens(values ...string) []string {
	var out []string
	for _, value := range values {
		out = append(out, strings.FieldsFunc(value, func(r rune) bool {
			return !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9')
		})...)
	}
	return out
}

func (s *Service) Find(name string) (*Server, error) {
	list, err := s.List()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if strings.EqualFold(list[i].Name, strings.TrimSpace(name)) {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("server not found: %s", name)
}

func (s *Service) Search(raw string, limit int) ([]Hit, error) {
	list, err := s.List()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.snapshot = list
	s.snapshotSet = true
	s.mu.Unlock()
	return s.searchList(list, raw, limit)
}

// SearchLocal ranks against the last inventory snapshot instead of re-reading
// the SSH config and hop config on every keystroke. It is used by the TUI to
// filter live like the pod TUI; call Refresh to pick up inventory changes.
func (s *Service) SearchLocal(raw string, limit int) ([]Hit, error) {
	s.mu.RLock()
	list := s.snapshot
	ready := s.snapshotSet
	s.mu.RUnlock()
	if !ready {
		fresh, err := s.List()
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.snapshot = fresh
		s.snapshotSet = true
		s.mu.Unlock()
		list = fresh
	}
	return s.searchList(list, raw, limit)
}

// Refresh invalidates the in-memory inventory snapshot.
func (s *Service) Refresh() {
	s.mu.Lock()
	s.snapshot = nil
	s.snapshotSet = false
	s.mu.Unlock()
}

func (s *Service) searchList(list []Server, raw string, limit int) ([]Hit, error) {
	query := search.Parse(normalizeQuery(raw))
	candidates := make([]search.Candidate, 0, len(list))
	byName := make(map[string]Server, len(list))
	for _, server := range list {
		candidate := search.NewCandidate(server.Name)
		candidate.Add(search.FieldServer, server.Name)
		candidate.Add(search.FieldHost, server.Host)
		candidate.Add(search.FieldSSH, server.SSH)
		candidate.Add(search.FieldUser, server.User)
		candidate.Add(search.FieldEnv, server.Env)
		for _, tag := range server.Tags {
			candidate.Add(search.FieldTag, tag)
		}
		candidate.Boost = 0
		candidates = append(candidates, candidate)
		byName[strings.ToLower(server.Name)] = server
	}
	ranked := search.NewEngine().Rank(query, candidates, limit)
	hits := make([]Hit, 0, len(ranked))
	for _, hit := range ranked {
		server, ok := byName[strings.ToLower(hit.Candidate.ID)]
		if !ok {
			continue
		}
		if len(query.Terms) > 0 {
			if len(hit.Matches) < len(query.Terms) {
				continue
			}
			if hit.Score < s.cfg.Search.MinScore {
				continue
			}
		}
		resolved := server
		resolved.ProxyJump = resolveProxyJumpFromMap(server.ProxyJump, byName)
		hits = append(hits, Hit{
			Server:     server,
			SSHCommand: s.sshCommandResolved(resolved),
			Score:      hit.Score,
			Percent:    hit.Percent(),
			Matches:    hit.Matches,
			Reasons:    hit.Reasons,
		})
	}
	return hits, nil
}

func normalizeQuery(raw string) string {
	tokens := strings.Fields(raw)
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		lower := strings.ToLower(strings.Trim(token, `"'`))
		if lower == "vm" || lower == "vms" {
			continue
		}
		if strings.HasPrefix(lower, "name:") {
			token = "server:" + token[len("name:"):]
		}
		out = append(out, token)
	}
	return strings.Join(out, " ")
}

func HasVMSelector(raw string) bool {
	for _, token := range strings.Fields(raw) {
		switch strings.ToLower(strings.Trim(token, `"'`)) {
		case "vm", "vms":
			return true
		}
	}
	return false
}

// SSHInvocation returns the command used to run a remote shell command for a
// server or connection, including sshpass when a password secret is configured.
func (s *Service) SSHInvocation(ctx context.Context, name, command string) (Invocation, error) {
	server, err := s.Find(name)
	if err != nil {
		return Invocation{}, err
	}
	extra := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "LogLevel=ERROR"}
	return s.invocation(ctx, *server, extra, command)
}

func (s *Service) invocation(ctx context.Context, server Server, extra []string, command string) (Invocation, error) {
	args := s.sshArgs(server, extra...)
	args = append(args, command)
	password, err := secret.Resolve(ctx, secret.Spec{
		Literal: server.passwordSpec.Password,
		Env:     server.passwordSpec.PasswordEnv,
		Command: server.passwordSpec.PasswordCommand,
		Field:   server.passwordSpec.PasswordField,
	})
	if err != nil {
		return Invocation{}, fmt.Errorf("resolve SSH password for %s: %w", server.Name, err)
	}
	if password == "" {
		return Invocation{Program: "ssh", Args: args}, nil
	}
	if _, err := exec.LookPath("sshpass"); err != nil {
		return Invocation{}, fmt.Errorf("password connection %s requires sshpass in PATH", server.Name)
	}
	args = withoutBatchMode(args)
	env := append(os.Environ(), "SSHPASS="+password)
	return Invocation{Program: "sshpass", Args: append([]string{"-e", "ssh"}, args...), Env: env}, nil
}

func withoutBatchMode(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "-o" && i+1 < len(args) && args[i+1] == "BatchMode=yes" {
			i++
			continue
		}
		if args[i] == "BatchMode=yes" {
			continue
		}
		out = append(out, args[i])
	}
	return out
}

func (s *Service) SSHArgs(name string) ([]string, error) {
	server, err := s.Find(name)
	if err != nil {
		return nil, err
	}
	return s.sshArgs(*server, "-o", "ConnectTimeout=10"), nil
}

// sshArgs builds the ssh argument list for a server, honouring per-server
// ssh_config and identity_file overrides before any extra options.
func (s *Service) sshArgs(server Server, extra ...string) []string {
	return s.sshArgsResolved(s.resolveProxyJump(server), extra...)
}

func (s *Service) sshArgsResolved(server Server, extra ...string) []string {
	args := s.sshConfigArgsFor(server)
	args = append(args, s.identityArgs(server)...)
	args = append(args, extra...)
	return append(args, sshTargetArgs(server)...)
}

func (s *Service) sshConfigArgsFor(server Server) []string {
	path := strings.TrimSpace(server.SSHConfig)
	if path == "" {
		path = s.sshPath
	}
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	return []string{"-F", path}
}

// identityArgs returns the per-server SSH key override, falling back to the
// global identity_file configured at the top level.
func (s *Service) identityArgs(server Server) []string {
	path := strings.TrimSpace(server.IdentityFile)
	if path == "" {
		path = strings.TrimSpace(s.identityPath)
	}
	if path == "" {
		return nil
	}
	return []string{"-i", path}
}

func (s *Service) SSHCommand(name string) (string, error) {
	server, err := s.Find(name)
	if err != nil {
		return "", err
	}
	return s.sshCommand(*server), nil
}

func (s *Service) sshCommand(server Server) string {
	return s.sshCommandResolved(s.resolveProxyJump(server))
}

func (s *Service) sshCommandResolved(server Server) string {
	args := s.sshArgsResolved(server, "-o", "ConnectTimeout=10")
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "ssh")
	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}
	return strings.Join(parts, " ")
}

// ResolveProxyJump turns a hop server name used as ProxyJump into an ssh -J
// target. Values that already look like user@host:port or a comma-separated
// jump list are returned unchanged.
func (s *Service) ResolveProxyJump(value string) string {
	jump := strings.TrimSpace(value)
	if jump == "" || strings.ContainsAny(jump, "@:,") {
		return jump
	}
	other, err := s.Find(jump)
	if err != nil {
		return jump
	}
	if spec := proxyJumpSpec(*other); spec != "" {
		return spec
	}
	return jump
}

func resolveProxyJumpFromMap(value string, byName map[string]Server) string {
	jump := strings.TrimSpace(value)
	if jump == "" {
		return jump
	}
	other, ok := byName[strings.ToLower(jump)]
	if !ok {
		return jump
	}
	if spec := proxyJumpSpec(other); spec != "" {
		return spec
	}
	return jump
}

func (s *Service) resolveProxyJump(server Server) Server {
	server.ProxyJump = s.ResolveProxyJump(server.ProxyJump)
	return server
}

func proxyJumpSpec(server Server) string {
	target := strings.TrimSpace(server.SSH)
	if target == "" {
		target = strings.TrimSpace(server.Host)
	}
	if target == "" {
		return ""
	}
	if server.User != "" {
		target = server.User + "@" + target
	}
	if server.Port > 0 && server.Port != 22 {
		target += ":" + strconv.Itoa(server.Port)
	}
	return target
}

func sshTargetArgs(server Server) []string {
	var args []string
	if server.User != "" {
		args = append(args, "-l", server.User)
	}
	if server.Port > 0 && server.Port != 22 {
		args = append(args, "-p", strconv.Itoa(server.Port))
	}
	if server.ProxyJump != "" {
		args = append(args, "-J", server.ProxyJump)
	}
	target := strings.TrimSpace(server.SSH)
	if target == "" {
		target = strings.TrimSpace(server.Host)
	}
	return append(args, target)
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	safe := true
	for _, r := range value {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && !strings.ContainsRune("-_./:@%+=,", r) {
			safe = false
			break
		}
	}
	if safe {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
