package servers

import (
	"sort"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
)

// SSHInventory lists every host alias found in the SSH config, ignoring import
// filters so the import picker can show what is available.
func SSHInventory(cfg *config.Config) []Server {
	if cfg == nil {
		cfg = config.Default()
	}
	ssh := loadSSHConfig(sshConfigPath(cfg))
	out := make([]Server, 0, len(ssh.aliases))
	for _, alias := range ssh.aliases {
		server := serverFromSSH(alias, ssh.resolve(alias))
		server.Source = "ssh"
		out = append(out, server)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}
