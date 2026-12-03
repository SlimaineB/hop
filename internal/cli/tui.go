package cli

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/glob"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/tui"
)

func (a *App) runTUI(service *app.Service, cfg *config.Config, query string) error {
	original := service
	defer func() {
		if service != nil && service != original {
			_ = service.Close()
		}
	}()
	for {
		outcome, err := a.runTUIOnce(service, cfg, query)
		if err != nil {
			return err
		}
		if outcome == nil {
			return nil
		}
		if outcome.HopContext != "" {
			if err := a.selectHopContext(outcome.HopContext); err != nil {
				return err
			}
		}
		nextCfg, _, err := config.Load(a.resolvedConfigPath())
		if err != nil {
			return err
		}
		applyRuntimeOverrides(nextCfg, a.flags)
		if service != nil {
			_ = service.Close()
		}
		nextService, err := app.New(nextCfg)
		if err != nil {
			return err
		}
		cfg = nextCfg
		service = nextService
	}
}

func (a *App) selectHopContext(name string) error {
	set, err := a.loadHopContexts()
	if err != nil {
		return err
	}
	ctx, ok := set.Find(name)
	if !ok {
		return fmt.Errorf("unknown hop context %q", name)
	}
	if err := set.SetDefault(ctx.Name); err != nil {
		fmt.Fprintf(os.Stderr, "hop: warning: could not persist hop context: %v\n", err)
	}
	a.contextName = ctx.Name
	a.configPath = ctx.Path
	return nil
}

func (a *App) runTUIOnce(service *app.Service, cfg *config.Config, query string) (*tui.Outcome, error) {
	if _, err := a.resolveEnv(cfg, query); err != nil {
		return nil, err
	}
	launcher := newWebLauncher(service, cfg, a.resolvedConfigPath())
	defer launcher.Close()
	launcher.setContextInfo(a.contextName, a.contextInfos())
	engine, diagErr := newDiagEngine(cfg)
	if diagErr != nil {
		return nil, diagErr
	}

	hopContexts, kubeContexts := a.tuiContexts(cfg)
	program := tea.NewProgram(
		tui.New(tui.Options{
			Service:          service,
			Initial:          query,
			Contexts:         splitList(a.flags.contexts),
			Namespaces:       splitList(a.flags.namespaces),
			Env:              a.flags.env,
			Limit:            a.flags.limit,
			ForceRefresh:     a.flags.refresh,
			OpenWeb:          launcher.OpenPod,
			Diagnostics:      engine,
			HopContext:       a.contextName,
			HopContexts:      hopContexts,
			KubeContexts:     kubeContexts,
			Environments:     kubeEnvironments(cfg, kubeContexts),
			SaveKubeContexts: a.saveKubeContexts,
			CreateHopContext: a.createHopContext,
		}),
		tea.WithAltScreen(),
	)
	final, err := program.Run()
	if err != nil {
		return nil, err
	}
	if model, ok := final.(tui.Model); ok {
		return model.Outcome(), nil
	}
	return nil, nil
}

func (a *App) tuiContexts(cfg *config.Config) ([]string, []tui.ContextChoice) {
	var hopContexts []string
	if a.contexts != nil {
		hopContexts = a.contexts.Names()
	}
	all, err := kube.ListAllContexts(cfg.Kube.Kubeconfigs)
	if err != nil {
		return hopContexts, nil
	}
	choices := make([]tui.ContextChoice, 0, len(all))
	for _, context := range all {
		resolved := cfg.Resolve(context.Name, context.Cluster)
		included := (len(cfg.Kube.IncludeContexts) == 0 || glob.MatchAny(cfg.Kube.IncludeContexts, context.Name)) &&
			!glob.MatchAny(cfg.Kube.ExcludeContexts, context.Name)
		choices = append(choices, tui.ContextChoice{
			Name:        context.Name,
			Cluster:     context.Cluster,
			Env:         resolved.Env,
			EnvOverride: cfg.Kube.ContextEnv[context.Name],
			Display:     resolved.Display,
			Included:    included,
		})
	}
	return hopContexts, choices
}

func (a *App) saveKubeContexts(excluded []string, env map[string]string) error {
	_, err := config.UpdateKubeContexts(a.resolvedConfigPath(), excluded, env)
	return err
}

func (a *App) createHopContext(name string) error {
	set, err := a.loadHopContexts()
	if err != nil {
		return err
	}
	if _, err := set.Create(name); err != nil {
		return err
	}
	a.contexts = set
	return nil
}

func kubeEnvironments(cfg *config.Config, choices []tui.ContextChoice) []string {
	values := append([]string(nil), cfg.Kube.EnvironmentList()...)
	seen := map[string]bool{}
	for _, value := range values {
		seen[value] = true
	}
	for _, choice := range choices {
		for _, value := range []string{choice.Env, choice.EnvOverride} {
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			values = append(values, value)
		}
	}
	return values
}
