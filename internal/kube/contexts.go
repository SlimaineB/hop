package kube

import (
	"fmt"
	"sort"

	"k8s.io/client-go/tools/clientcmd"
)

// ListAllContexts returns every context from the kubeconfig files, ignoring the
// include/exclude filters. It feeds the context pickers in the TUI and web UI.
func ListAllContexts(kubeconfigs []string) ([]Context, error) {
	rules := buildLoadingRules(kubeconfigs)
	raw, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		rules,
		&clientcmd.ConfigOverrides{},
	).RawConfig()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig: %w", err)
	}
	contexts := make([]Context, 0, len(raw.Contexts))
	for name, kubeCtx := range raw.Contexts {
		cluster := ""
		user := ""
		if kubeCtx != nil {
			cluster = kubeCtx.Cluster
			user = kubeCtx.AuthInfo
		}
		contexts = append(contexts, Context{Name: name, Cluster: cluster, User: user})
	}
	sort.Slice(contexts, func(i, j int) bool { return contexts[i].Name < contexts[j].Name })
	return contexts, nil
}
