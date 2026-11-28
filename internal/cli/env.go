package cli

import (
	"fmt"
	"strings"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
)

// resolveEnv returns the environment filter to apply. It is optional: without
// an explicit --env flag or env: term, the search covers every context in the
// current hop context.
func (a *App) resolveEnv(cfg *config.Config, query string) (string, error) {
	if env := strings.TrimSpace(a.flags.env); env != "" {
		if err := validateEnv(cfg, env); err != nil {
			return "", err
		}
		if isAllEnv(env) {
			return "", nil
		}
		return env, nil
	}
	if env := app.EnvironmentFromQuery(cfg, query); env != "" {
		if err := validateEnv(cfg, env); err != nil {
			return "", err
		}
		return env, nil
	}
	return "", nil
}

func validateEnv(cfg *config.Config, env string) error {
	if isAllEnv(env) {
		return nil
	}
	for _, part := range strings.Split(env, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !cfg.Kube.HasEnvironment(part) {
			return fmt.Errorf("unknown environment %q: choose %s", part, strings.Join(cfg.Kube.EnvironmentList(), ", "))
		}
	}
	return nil
}

func isAllEnv(env string) bool {
	env = strings.TrimSpace(env)
	return strings.EqualFold(env, "all") || env == "*"
}
