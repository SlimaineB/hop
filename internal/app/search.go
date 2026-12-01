package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/glob"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/search"
)

var ErrNotReady = errors.New("pod snapshot is not ready")

type SearchRequest struct {
	Query        string
	Contexts     []string
	Namespaces   []string
	Env          string
	Limit        int
	ForceRefresh bool
	WarmContexts []string
	FullSnapshot bool
}

type HitView struct {
	search.Hit
	Pod   kube.Pod             `json:"pod"`
	Links config.RenderedLinks `json:"links"`
}

type Meta struct {
	FetchedAt      time.Time           `json:"fetched_at"`
	FetchDuration  time.Duration       `json:"fetch_duration"`
	FromCache      bool                `json:"from_cache"`
	CacheAge       time.Duration       `json:"cache_age"`
	Contexts       []kube.Context      `json:"contexts"`
	Errors         []kube.ContextError `json:"errors,omitempty"`
	TotalPods      int                 `json:"total_pods"`
	Truncated      bool                `json:"truncated,omitempty"`
	EstimatedTotal int64               `json:"estimated_total,omitempty"`
}

type SearchResult struct {
	Query          search.Query  `json:"query"`
	Hits           []HitView     `json:"hits"`
	Total          int           `json:"total"`
	Eligible       int           `json:"eligible"`
	Matched        int           `json:"matched"`
	Meta           Meta          `json:"meta"`
	Stats          Stats         `json:"stats"`
	SearchDuration time.Duration `json:"search_duration"`
}

type Stats struct {
	Total      int `json:"total"`
	Running    int `json:"running"`
	Ready      int `json:"ready"`
	NotReady   int `json:"not_ready"`
	Pending    int `json:"pending"`
	Failed     int `json:"failed"`
	Restarts   int `json:"restarts"`
	Contexts   int `json:"contexts"`
	Namespaces int `json:"namespaces"`
}

func (s *Service) Search(ctx context.Context, req SearchRequest) (*SearchResult, error) {
	start := time.Now()
	if strings.EqualFold(strings.TrimSpace(req.Env), "all") || strings.TrimSpace(req.Env) == "*" {
		req.Env = ""
	}
	env := s.requestEnv(req)
	warmContexts, err := s.warmContexts(ctx, req, env)
	if err != nil {
		return nil, err
	}
	query := search.Parse(req.Query)
	scope := scopeForRequest(query, req)
	if !req.FullSnapshot && scope.Targeted() {
		if entry, err := s.warmScoped(ctx, warmContexts, scope, req.ForceRefresh); err == nil {
			return s.rankScoped(entry, req, start), nil
		}
	}
	snap, err := s.Warm(ctx, WarmRequest{Contexts: warmContexts, ForceRefresh: req.ForceRefresh})
	if err != nil {
		return nil, err
	}
	return s.rank(snap, req, start), nil
}

type queryScope struct {
	Namespaces    []string
	LabelSelector string
}

func (q queryScope) Targeted() bool {
	return len(q.Namespaces) > 0 || q.LabelSelector != ""
}

func scopeForRequest(query search.Query, req SearchRequest) queryScope {
	scope := scopeFromQuery(query)
	if len(req.Namespaces) > 0 && allPushableNamespaces(req.Namespaces) {
		scope.Namespaces = append([]string(nil), req.Namespaces...)
	}
	return scope
}

func scopeFromQuery(query search.Query) queryScope {
	var scope queryScope
	namespaces := query.Filters[search.FieldNamespace]
	if allPushableNamespaces(namespaces) {
		scope.Namespaces = append(scope.Namespaces, namespaces...)
	}
	var selectors []string
	for _, value := range query.Filters[search.FieldLabel] {
		if selector, ok := pushableLabel(value); ok {
			selectors = append(selectors, selector)
		}
	}
	if len(selectors) > 0 {
		scope.LabelSelector = strings.Join(selectors, ",")
	}
	return scope
}

func allPushableNamespaces(values []string) bool {
	if len(values) == 0 {
		return false
	}
	for _, value := range values {
		if !pushableNamespace(value) {
			return false
		}
	}
	return true
}

func pushableNamespace(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && !strings.HasPrefix(value, "!") && !strings.ContainsAny(value, "*?[")
}

func pushableLabel(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "!") || strings.ContainsAny(value, "*?[") {
		return "", false
	}
	key, val, ok := strings.Cut(value, "=")
	if !ok || strings.TrimSpace(key) == "" || strings.TrimSpace(val) == "" {
		return "", false
	}
	return strings.TrimSpace(key) + "=" + strings.TrimSpace(val), true
}

func (s *Service) requestEnv(req SearchRequest) string {
	if env := strings.TrimSpace(req.Env); env != "" && !strings.EqualFold(env, "all") && env != "*" {
		return env
	}
	return EnvironmentFromQuery(s.cfg, req.Query)
}

// EnvironmentFromQuery resolves an environment from env: filters or from a
// free-form term that exactly matches one of the configured environments.
func EnvironmentFromQuery(cfg *config.Config, query string) string {
	parsed := search.Parse(query)
	values := make([]string, 0, len(parsed.Filters[search.FieldEnv]))
	for _, value := range parsed.Filters[search.FieldEnv] {
		if strings.HasPrefix(strings.TrimSpace(value), "!") {
			continue
		}
		values = append(values, value)
	}
	if len(values) > 0 {
		return strings.Join(values, ",")
	}
	if cfg == nil {
		return ""
	}
	seen := map[string]bool{}
	for _, term := range parsed.Terms {
		env, ok := cfg.Kube.MatchEnvironment(term)
		if !ok || seen[env] {
			continue
		}
		seen[env] = true
		values = append(values, env)
	}
	return strings.Join(values, ",")
}

func (s *Service) warmContexts(ctx context.Context, req SearchRequest, env string) ([]string, error) {
	if len(req.WarmContexts) > 0 {
		return req.WarmContexts, nil
	}
	if len(req.Contexts) > 0 {
		return req.Contexts, nil
	}
	parsed := search.Parse(req.Query)
	var contextPatterns []string
	for _, value := range parsed.Filters[search.FieldContext] {
		if value != "" && !strings.HasPrefix(strings.TrimSpace(value), "!") {
			contextPatterns = append(contextPatterns, value)
		}
	}
	if len(contextPatterns) > 0 {
		contexts, err := s.Contexts(ctx)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(contexts))
		for _, clusterCtx := range contexts {
			if glob.MatchAny(contextPatterns, clusterCtx.Name) {
				names = append(names, clusterCtx.Name)
			}
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("no Kubernetes context matches %s", strings.Join(contextPatterns, ","))
		}
		return names, nil
	}
	if env == "" || strings.EqualFold(env, "all") || env == "*" {
		return nil, nil
	}
	contexts, err := s.Contexts(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(contexts))
	for _, clusterCtx := range contexts {
		if matchEnv(env, clusterCtx.Env) {
			names = append(names, clusterCtx.Name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no Kubernetes context matches environment %q", env)
	}
	return names, nil
}

func (s *Service) SearchLocal(req SearchRequest) (*SearchResult, error) {
	snap := s.Snapshot()
	if snap == nil {
		return nil, ErrNotReady
	}
	return s.rank(snap, req, time.Now()), nil
}

func (s *Service) rank(snap *Snapshot, req SearchRequest, start time.Time) *SearchResult {
	s.mu.RLock()
	candidates := s.candidates
	index := s.podIndex
	version := s.snapshotVersion
	s.mu.RUnlock()
	return s.rankCandidates(snap, candidates, index, version, req, start, true)
}

func (s *Service) rankScoped(entry *scopedSnapshot, req SearchRequest, start time.Time) *SearchResult {
	return s.rankCandidates(entry.Snapshot, entry.Candidates, entry.Index, 0, req, start, false)
}

func (s *Service) rankCandidates(snap *Snapshot, candidates []search.Candidate, index map[string]int, version uint64, req SearchRequest, start time.Time, useCache bool) *SearchResult {
	if strings.EqualFold(strings.TrimSpace(req.Env), "all") || strings.TrimSpace(req.Env) == "*" {
		req.Env = ""
	}
	if req.Env == "" {
		req.Env = s.requestEnv(req)
	}
	query := search.Parse(req.Query)

	var filtered []search.Candidate
	if useCache {
		filtered = s.filteredCandidates(candidates, index, snap.Pods, version, req)
	} else {
		filtered = filterCandidates(candidates, index, snap.Pods, req)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = s.cfg.Search.Limit
	}
	hits := s.engine.RankMin(query, filtered, limit, s.cfg.Search.MinScore)

	views := make([]HitView, 0, len(hits))
	for _, hit := range hits {
		pos, ok := index[hit.Candidate.ID]
		if !ok || pos < 0 || pos >= len(snap.Pods) {
			continue
		}
		pod := snap.Pods[pos]
		views = append(views, HitView{
			Hit:   hit,
			Pod:   pod,
			Links: s.LinksFor(pod, query.TimeRange),
		})
	}

	meta := Meta{TotalPods: len(snap.Pods)}
	if snap != nil {
		meta = Meta{
			FetchedAt:      snap.FetchedAt,
			FetchDuration:  snap.Duration,
			FromCache:      snap.FromCache,
			CacheAge:       snap.CacheAge,
			Contexts:       snap.Contexts,
			Errors:         snap.Errors,
			TotalPods:      len(snap.Pods),
			Truncated:      snap.Truncated,
			EstimatedTotal: snap.EstimatedTotal,
		}
	}

	return &SearchResult{
		Query:          query,
		Hits:           views,
		Total:          len(snap.Pods),
		Eligible:       len(filtered),
		Matched:        len(views),
		Meta:           meta,
		Stats:          statsFromSnapshot(snap),
		SearchDuration: time.Since(start),
	}
}

func (s *Service) filteredCandidates(candidates []search.Candidate, index map[string]int, pods []kube.Pod, version uint64, req SearchRequest) []search.Candidate {
	if len(req.Contexts) == 0 && len(req.Namespaces) == 0 && req.Env == "" {
		return candidates
	}
	key := fmt.Sprintf("%d\x1f%s\x1f%s\x1f%s", version, strings.Join(req.Contexts, "\x1e"), strings.Join(req.Namespaces, "\x1e"), req.Env)
	s.filterMu.Lock()
	defer s.filterMu.Unlock()
	if s.filterVersion == version && s.filterKey == key {
		return s.filtered
	}
	filtered := filterCandidates(candidates, index, pods, req)
	s.filterVersion = version
	s.filterKey = key
	s.filtered = filtered
	return filtered
}

func (s *Service) warmScoped(ctx context.Context, contexts []string, scope queryScope, force bool) (*scopedSnapshot, error) {
	ttl := s.cfg.Kube.CacheTTL.Get()
	key := scopedKey(contexts, scope)
	if !force {
		if entry := s.freshScoped(key); entry != nil {
			return entry, nil
		}
	}

	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()

	if !force {
		if entry := s.freshScoped(key); entry != nil {
			return entry, nil
		}
	}

	result, err := s.provider.ListPods(ctx, kube.ListOptions{
		Contexts:          contexts,
		Namespaces:        scope.Namespaces,
		LabelSelector:     scope.LabelSelector,
		ExcludeNamespaces: s.cfg.Kube.ExcludeNamespaces,
		Concurrency:       s.cfg.Kube.Concurrency,
		Timeout:           s.cfg.Kube.RequestTimeout.Get(),
		ResolveOwners:     s.cfg.Kube.ResolveOwners,
		MaxPods:           s.cfg.Kube.MaxPods,
		MaxPodsPerContext: s.cfg.Kube.MaxPodsPerContext,
	})
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{
		Pods:           result.Pods,
		Contexts:       result.Contexts,
		Errors:         result.Errors,
		FetchedAt:      result.FetchedAt,
		Duration:       result.Duration,
		Truncated:      result.Truncated,
		EstimatedTotal: result.EstimatedTotal,
	}
	s.enrich(snap)
	applyMaxPods(snap, s.cfg.Kube.MaxPods)
	candidates, index := buildCandidates(snap.Pods)
	entry := &scopedSnapshot{
		Snapshot:   snap,
		Candidates: candidates,
		Index:      index,
		FetchedAt:  snap.FetchedAt,
	}
	if ttl > 0 {
		s.mu.Lock()
		s.scoped[key] = entry
		s.mu.Unlock()
	}
	return entry, nil
}

func scopedKey(contexts []string, scope queryScope) string {
	return strings.Join(contexts, ",") + "\x1f" + strings.Join(scope.Namespaces, ",") + "\x1f" + scope.LabelSelector
}

func (s *Service) freshScoped(key string) *scopedSnapshot {
	ttl := s.cfg.Kube.CacheTTL.Get()
	if ttl <= 0 {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.scoped[key]
	if !ok || entry.Snapshot == nil || len(entry.Snapshot.Errors) > 0 {
		return nil
	}
	if time.Since(entry.FetchedAt) >= ttl {
		return nil
	}
	return entry
}

func (s *Service) LinksFor(pod kube.Pod, rng *search.TimeRange) config.RenderedLinks {
	resolved := s.mustResolve(pod)
	container := ""
	if len(pod.Containers) > 0 {
		container = pod.Containers[0].Name
	}
	owner := pod.OwnerName
	if owner == "" {
		owner = pod.Workload
	}
	data := config.TemplateData{
		Context:   pod.Context,
		Cluster:   pod.Cluster,
		Env:       pod.Env,
		OrgID:     resolved.OrgID,
		Namespace: pod.Namespace,
		Pod:       pod.Name,
		Container: container,
		Owner:     owner,
	}
	if rng != nil {
		data.From = rng.From
		data.To = rng.To
	}
	return resolved.Links.Render(data)
}

func (s *Service) Stats() Stats {
	return statsFromSnapshot(s.Snapshot())
}

func statsFromSnapshot(snap *Snapshot) Stats {
	stats := Stats{}
	if snap == nil {
		return stats
	}
	namespaces := map[string]bool{}
	contexts := map[string]bool{}
	for _, pod := range snap.Pods {
		stats.Total++
		namespaces[pod.Context+"/"+pod.Namespace] = true
		contexts[pod.Context] = true
		stats.Restarts += int(pod.Restarts)
		switch pod.Phase {
		case "Running":
			stats.Running++
		case "Pending":
			stats.Pending++
		case "Failed":
			stats.Failed++
		}
		if pod.Ready {
			stats.Ready++
		} else {
			stats.NotReady++
		}
	}
	stats.Contexts = len(contexts)
	stats.Namespaces = len(namespaces)
	return stats
}
