package web

import (
	"net/http"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
)

type connectionCard struct {
	Name       string
	Type       string
	Target     string
	Auth       []string
	Env        string
	Proxy      string
	SSHConfig  string
	Identity   string
	Servers    []string
	Apps       []string
	References int
}

type connectionsData struct {
	Title       string
	Script      string
	Connections []connectionCard
	ReadOnly    bool
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	cfg := s.connectionsConfig()
	s.render(w, http.StatusOK, "connections.html", connectionsData{
		Title:       "Connections",
		Script:      "connections.js",
		Connections: connectionCards(cfg),
		ReadOnly:    strings.TrimSpace(s.options.ConfigPath) == "",
	})
}

func (s *Server) connectionsConfig() *config.Config {
	if path := strings.TrimSpace(s.options.ConfigPath); path != "" {
		if cfg, _, err := config.Load(path); err == nil {
			return cfg
		}
	}
	if s.options.Config != nil {
		return s.options.Config
	}
	return config.Default()
}

func connectionCards(cfg *config.Config) []connectionCard {
	if cfg == nil {
		return nil
	}
	serversByConnection := map[string][]string{}
	for _, server := range cfg.Servers {
		name := strings.TrimSpace(server.Connection)
		if name != "" {
			key := strings.ToLower(name)
			serversByConnection[key] = append(serversByConnection[key], server.Name)
		}
	}
	appsByConnection := map[string][]string{}
	for _, app := range cfg.Apps {
		addAppReference(appsByConnection, app.Server, app.Name)
		for _, component := range app.Components {
			addAppReference(appsByConnection, component.Server, app.Name)
			for _, probe := range component.Probes {
				addAppReference(appsByConnection, probe.Server, app.Name)
			}
		}
		for _, probe := range app.Probes {
			addAppReference(appsByConnection, probe.Server, app.Name)
		}
		for _, command := range app.Commands {
			addAppReference(appsByConnection, command.Server, app.Name)
		}
	}
	cards := make([]connectionCard, 0, len(cfg.Connections))
	for _, connection := range cfg.Connections {
		key := strings.ToLower(connection.Name)
		card := connectionCard{
			Name:      connection.Name,
			Type:      firstNonEmpty(connection.Type, "ssh"),
			Target:    connectionTarget(connection),
			Auth:      connectionAuth(connection),
			Env:       connection.Env,
			Proxy:     connection.ProxyJump,
			SSHConfig: connection.SSHConfig,
			Identity:  connection.IdentityFile,
			Servers:   serversByConnection[key],
			Apps:      appsByConnection[key],
		}
		card.References = len(card.Servers) + len(card.Apps)
		cards = append(cards, card)
	}
	return cards
}

func addAppReference(refs map[string][]string, server, app string) {
	server = strings.TrimSpace(server)
	app = strings.TrimSpace(app)
	if server == "" || app == "" {
		return
	}
	key := strings.ToLower(server)
	for _, existing := range refs[key] {
		if existing == app {
			return
		}
	}
	refs[key] = append(refs[key], app)
}

func connectionTarget(connection config.ConnectionConfig) string {
	if alias := strings.TrimSpace(connection.SSH); alias != "" {
		return "ssh " + alias
	}
	host := strings.TrimSpace(connection.Host)
	if host == "" {
		return "not configured"
	}
	target := host
	if user := strings.TrimSpace(connection.User); user != "" {
		target = user + "@" + host
	}
	if connection.Port > 0 {
		target += ":" + itoa(connection.Port)
	}
	return target
}

func connectionAuth(connection config.ConnectionConfig) []string {
	var auth []string
	switch {
	case strings.TrimSpace(connection.PasswordCommand) != "":
		auth = append(auth, "password via command")
	case strings.TrimSpace(connection.PasswordEnv) != "":
		auth = append(auth, "password env "+strings.TrimSpace(connection.PasswordEnv))
	case strings.TrimSpace(connection.Password) != "":
		auth = append(auth, "password set")
	}
	if field := strings.TrimSpace(connection.PasswordField); field != "" && len(auth) > 0 {
		auth[len(auth)-1] += " · field " + field
	}
	switch {
	case strings.TrimSpace(connection.TokenCommand) != "":
		auth = append(auth, "token via command")
	case strings.TrimSpace(connection.TokenEnv) != "":
		auth = append(auth, "token env "+strings.TrimSpace(connection.TokenEnv))
	case strings.TrimSpace(connection.Token) != "":
		auth = append(auth, "token set")
	}
	if field := strings.TrimSpace(connection.TokenField); field != "" && len(auth) > 0 && strings.HasPrefix(auth[len(auth)-1], "token") {
		auth[len(auth)-1] += " · field " + field
	}
	if len(auth) == 0 {
		if strings.TrimSpace(connection.IdentityFile) != "" {
			auth = append(auth, "ssh key")
		} else {
			auth = append(auth, "ssh agent / defaults")
		}
	}
	return auth
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for value > 0 {
		i--
		digits[i] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[i:])
}
