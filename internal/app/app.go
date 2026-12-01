package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/cache"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/glob"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/search"
)

type Service struct {
	cfg         *config.Config
	provider    kube.Provider
	engine      *search.Engine
	cache       *cache.Store
	fingerprint string

	fetchMu sync.Mutex

	mu              sync.RWMutex
	snapshot        *Snapshot
	snapshotKey     string
	snapshotVersion uint64
	candidates      []search.Candidate
	podIndex        map[string]int
	contextCache    map[string]contextSnapshot
	scoped          map[string]*scopedSnapshot

	filterMu      sync.Mutex
	filterVersion uint64
	filterKey     string
	filtered      []search.Candidate

	cacheSaveMu sync.Mutex
	cacheSaveWG sync.WaitGroup

	metricsMu sync.Mutex
	metrics   *kube.MetricsResult
	metricsAt time.Time
}

type Snapshot struct {
	Pods           []kube.Pod          `json:"pods"`
	Contexts       []kube.Context      `json:"contexts"`
	Errors         []kube.ContextError `json:"errors,omitempty"`
	FetchedAt      time.Time           `json:"fetched_at"`
	Duration       time.Duration       `json:"duration"`
	FromCache      bool                `json:"from_cache"`
	CacheAge       time.Duration       `json:"cache_age"`
	Truncated      bool                `json:"truncated,omitempty"`
	EstimatedTotal int64               `json:"estimated_total,omitempty"`
}

type WarmRequest struct {
	Contexts     []string
	ForceRefresh bool
}

type contextSnapshot struct {
	Context        string     `json:"context"`
	Pods           []kube.Pod `json:"pods"`
	FetchedAt      time.Time  `json:"fetched_at"`
	Error          string     `json:"error,omitempty"`
	EstimatedTotal int64      `json:"estimated_total,omitempty"`
	Truncated      bool       `json:"truncated,omitempty"`
}

type scopedSnapshot struct {
	Snapshot   *Snapshot
	Candidates []search.Candidate
	Index      map[string]int
	FetchedAt  time.Time
}

func New(cfg *config.Config) (*Service, error) {
	if cfg.SourceDisabled("pods") {
		return NewWithProvider(cfg, kube.NewDisabled())
	}
	provider := kube.NewClientGo(kube.Options{
		Kubeconfigs:     cfg.Kube.Kubeconfigs,
		IncludeContexts: cfg.Kube.IncludeContexts,
		ExcludeContexts: cfg.Kube.ExcludeContexts,
		RequestTimeout:  cfg.Kube.RequestTimeout.Get(),
	})
	return NewWithProvider(cfg, provider)
}

func NewWithProvider(cfg *config.Config, provider kube.Provider) (*Service, error) {
	store, err := cache.New()
	if err != nil {
		store = nil
	}
	return &Service{
		cfg:          cfg,
		provider:     provider,
		engine:       search.NewEngine(),
		cache:        store,
		fingerprint:  cfg.Fingerprint(),
		podIndex:     map[string]int{},
		contextCache: map[string]contextSnapshot{},
		scoped:       map[string]*scopedSnapshot{},
	}, nil
}

func (s *Service) Config() *config.Config { return s.cfg }

func (s *Service) ActionOptions() actions.Options {
	return actions.Options{Kubeconfigs: s.cfg.Kube.Kubeconfigs}
}

func (s *Service) ActionOptionsFor(rng *search.TimeRange) actions.Options {
	opts := s.ActionOptions()
	if rng != nil {
		opts.From = rng.From
		opts.To = rng.To
	}
	return opts
}

func (s *Service) Contexts(ctx context.Context) ([]kube.Context, error) {
	contexts, err := s.provider.Contexts(ctx)
	for i := range contexts {
		resolved := s.cfg.Resolve(contexts[i].Name, contexts[i].Cluster)
		contexts[i].Env = resolved.Env
		contexts[i].Display = resolved.Display
		if resolved.Workspace != nil {
			contexts[i].Workspace = resolved.Workspace.Name
		}
	}
	return contexts, err
}

func (s *Service) currentFresh(key string) *Snapshot {
	ttl := s.cfg.Kube.CacheTTL.Get()
	if ttl <= 0 {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.snapshot != nil && s.snapshotKey == key && len(s.snapshot.Errors) == 0 && time.Since(s.snapshot.FetchedAt) < ttl {
		return s.snapshot
	}
	return nil
}

func (s *Service) Warm(ctx context.Context, req WarmRequest) (*Snapshot, error) {
	started := time.Now()
	ttl := s.cfg.Kube.CacheTTL.Get()
	key := s.cacheKey(req)
	if !req.ForceRefresh {
		if snap := s.currentFresh(key); snap != nil {
			return snap, nil
		}
	}

	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()

	if !req.ForceRefresh {
		if snap := s.currentFresh(key); snap != nil {
			return snap, nil
		}
	}

	contexts, err := s.Contexts(ctx)
	if err != nil && len(contexts) == 0 {
		return nil, err
	}
	selected := selectContexts(contexts, req.Contexts)
	if len(selected) == 0 {
		if len(req.Contexts) > 0 {
			return nil, fmt.Errorf("no context matches %s", strings.Join(req.Contexts, ","))
		}
		snap := &Snapshot{Contexts: contexts, FetchedAt: time.Now(), Duration: time.Since(started)}
		s.install(snap, key)
		return snap, nil
	}

	now := time.Now()
	entries := make(map[string]contextSnapshot, len(selected))
	stale := make([]string, 0, len(selected))
	for _, item := range selected {
		entry, ok := s.contextEntry(item.Name, ttl, now)
		if !ok {
			stale = append(stale, item.Name)
			continue
		}
		entries[item.Name] = entry
		if req.ForceRefresh || ttl <= 0 || entry.Error != "" || entry.FetchedAt.IsZero() || now.Sub(entry.FetchedAt) >= ttl {
			stale = append(stale, item.Name)
		}
	}

	if len(stale) > 0 {
		result, listErr := s.provider.ListPods(ctx, kube.ListOptions{
			Contexts:          stale,
			Namespaces:        s.cfg.Kube.Namespaces,
			ExcludeNamespaces: s.cfg.Kube.ExcludeNamespaces,
			Concurrency:       s.cfg.Kube.Concurrency,
			Timeout:           s.cfg.Kube.RequestTimeout.Get(),
			ResolveOwners:     s.cfg.Kube.ResolveOwners,
			MaxPods:           s.cfg.Kube.MaxPods,
			MaxPodsPerContext: s.cfg.Kube.MaxPodsPerContext,
		})
		if listErr != nil {
			if len(entries) == 0 {
				return nil, listErr
			}
			for _, name := range stale {
				entry := entries[name]
				entry.Context = name
				entry.Error = listErr.Error()
				entries[name] = entry
				s.storeContextEntry(entry, ttl)
			}
		} else {
			s.applyListResult(stale, entries, *result, ttl, now)
		}
	}

	snap := s.snapshotFromContexts(contexts, selected, entries, now, started, len(stale) == 0)
	s.enrich(snap)
	applyMaxPods(snap, s.cfg.Kube.MaxPods)
	s.install(snap, key)
	return snap, nil
}

func (s *Service) applyListResult(stale []string, entries map[string]contextSnapshot, result kube.ListResult, ttl time.Duration, now time.Time) {
	podsByContext := make(map[string][]kube.Pod, len(stale))
	for _, pod := range result.Pods {
		podsByContext[pod.Context] = append(podsByContext[pod.Context], pod)
	}
	errorsByContext := make(map[string]string, len(result.Errors))
	for _, item := range result.Errors {
		errorsByContext[item.Context] = item.Error
	}
	fetchedAt := result.FetchedAt
	if fetchedAt.IsZero() {
		fetchedAt = now
	}
	for _, name := range stale {
		entry := entries[name]
		entry.Context = name
		if msg := errorsByContext[name]; msg != "" {
			entry.Error = msg
			entries[name] = entry
			s.storeContextEntry(entry, ttl)
			continue
		}
		entry.Pods = podsByContext[name]
		entry.Error = ""
		entry.FetchedAt = fetchedAt
		entry.EstimatedTotal = int64(len(entry.Pods))
		if len(stale) == 1 && result.EstimatedTotal > entry.EstimatedTotal {
			entry.EstimatedTotal = result.EstimatedTotal
		}
		entry.Truncated = len(stale) == 1 && result.Truncated
		if s.cfg.Kube.MaxPodsPerContext > 0 && len(entry.Pods) >= s.cfg.Kube.MaxPodsPerContext {
			entry.Truncated = true
		}
		entries[name] = entry
		s.storeContextEntry(entry, ttl)
	}
}

func (s *Service) snapshotFromContexts(contexts, selected []kube.Context, entries map[string]contextSnapshot, now, started time.Time, fromCache bool) *Snapshot {
	snap := &Snapshot{Contexts: contexts, FromCache: fromCache}
	var oldest time.Time
	for _, item := range selected {
		entry, ok := entries[item.Name]
		if !ok {
			continue
		}
		snap.Pods = append(snap.Pods, entry.Pods...)
		if entry.Error != "" {
			snap.Errors = append(snap.Errors, kube.ContextError{Context: item.Name, Error: entry.Error})
		}
		if entry.Truncated {
			snap.Truncated = true
		}
		estimated := entry.EstimatedTotal
		if estimated < int64(len(entry.Pods)) {
			estimated = int64(len(entry.Pods))
		}
		snap.EstimatedTotal += estimated
		if !entry.FetchedAt.IsZero() && (oldest.IsZero() || entry.FetchedAt.Before(oldest)) {
			oldest = entry.FetchedAt
		}
	}
	if oldest.IsZero() {
		oldest = now
	}
	snap.FetchedAt = oldest
	snap.Duration = time.Since(started)
	if fromCache {
		snap.CacheAge = now.Sub(oldest)
	}
	if snap.EstimatedTotal > int64(len(snap.Pods)) {
		snap.Truncated = true
	}
	return snap
}

func (s *Service) contextEntry(name string, ttl time.Duration, now time.Time) (contextSnapshot, bool) {
	s.mu.RLock()
	entry, ok := s.contextCache[name]
	s.mu.RUnlock()
	if ok {
		return entry, true
	}
	if s.cache == nil || ttl <= 0 {
		return contextSnapshot{}, false
	}
	var cached contextSnapshot
	savedAt, ok, err := s.cache.Load(s.contextCacheKey(name), &cached)
	if err != nil || !ok {
		return contextSnapshot{}, false
	}
	if cached.Context == "" {
		cached.Context = name
	}
	if cached.FetchedAt.IsZero() {
		cached.FetchedAt = savedAt
	}
	s.mu.Lock()
	s.contextCache[name] = cached
	s.mu.Unlock()
	return cached, true
}

func (s *Service) storeContextEntry(entry contextSnapshot, ttl time.Duration) {
	s.mu.Lock()
	s.contextCache[entry.Context] = entry
	s.mu.Unlock()
	if s.cache == nil || ttl <= 0 {
		return
	}
	key := s.contextCacheKey(entry.Context)
	s.cacheSaveWG.Add(1)
	go func() {
		defer s.cacheSaveWG.Done()
		s.cacheSaveMu.Lock()
		defer s.cacheSaveMu.Unlock()
		s.mu.RLock()
		current, ok := s.contextCache[entry.Context]
		s.mu.RUnlock()
		if !ok || !current.FetchedAt.Equal(entry.FetchedAt) || current.Error != entry.Error || len(current.Pods) != len(entry.Pods) {
			return
		}
		_ = s.cache.Save(key, entry)
	}()
}

func (s *Service) contextCacheKey(name string) string {
	var b strings.Builder
	fingerprint := s.fingerprint
	if fingerprint == "" {
		fingerprint = s.cfg.Fingerprint()
	}
	b.WriteString(fingerprint)
	b.WriteByte('\n')
	b.WriteString("context=")
	b.WriteString(name)
	b.WriteByte('\n')
	b.WriteString("kubeconfig=")
	b.WriteString(strings.Join(s.cfg.Kube.Kubeconfigs, string(os.PathListSeparator)))
	b.WriteByte('\n')
	b.WriteString("env_kubeconfig=")
	b.WriteString(os.Getenv("KUBECONFIG"))
	sum := sha256.Sum256([]byte(b.String()))
	return "pods-context-" + hex.EncodeToString(sum[:])[:16]
}

func selectContexts(all []kube.Context, patterns []string) []kube.Context {
	if len(patterns) == 0 {
		return all
	}
	selected := make([]kube.Context, 0, len(all))
	for _, item := range all {
		if glob.MatchAny(patterns, item.Name) {
			selected = append(selected, item)
		}
	}
	return selected
}

func applyMaxPods(snap *Snapshot, max int) {
	if max <= 0 || len(snap.Pods) <= max {
		return
	}
	snap.Pods = snap.Pods[:max]
	snap.Truncated = true
	if snap.EstimatedTotal < int64(max) {
		snap.EstimatedTotal = int64(max)
	}
}

func (s *Service) enrich(snap *Snapshot) {
	resolvedByContext := make(map[string]config.Resolved, len(snap.Contexts))
	for i := range snap.Contexts {
		resolved := s.cfg.Resolve(snap.Contexts[i].Name, snap.Contexts[i].Cluster)
		resolvedByContext[snap.Contexts[i].Name] = resolved
		snap.Contexts[i].Env = resolved.Env
		snap.Contexts[i].Display = resolved.Display
		if resolved.Workspace != nil {
			snap.Contexts[i].Workspace = resolved.Workspace.Name
		}
	}
	for i := range snap.Pods {
		pod := &snap.Pods[i]
		resolved, ok := resolvedByContext[pod.Context]
		if !ok {
			resolved = s.cfg.Resolve(pod.Context, pod.Cluster)
		}
		applyPodResolved(pod, resolved)
	}
	sort.SliceStable(snap.Pods, func(i, j int) bool {
		return snap.Pods[i].StartTime.After(snap.Pods[j].StartTime)
	})
}

func enrichPod(pod *kube.Pod, cfg *config.Config) {
	applyPodResolved(pod, cfg.Resolve(pod.Context, pod.Cluster))
}

func applyPodResolved(pod *kube.Pod, resolved config.Resolved) {
	pod.Env = resolved.Env
	pod.Display = resolved.Display
	if pod.Workload == "" {
		pod.Workload = pod.OwnerName
	}
}

func (s *Service) install(snap *Snapshot, key string) {
	candidates, index := buildCandidates(snap.Pods)
	s.mu.Lock()
	s.snapshot = snap
	s.snapshotKey = key
	s.snapshotVersion++
	s.candidates = candidates
	s.podIndex = index
	s.mu.Unlock()
}

func (s *Service) Snapshot() *Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot
}

func (s *Service) ClearCache() (int, error) {
	if s.cache == nil {
		return 0, nil
	}
	return s.cache.Clear()
}

func (s *Service) CacheDir() string {
	if s.cache == nil {
		return ""
	}
	return s.cache.Dir()
}

func (s *Service) Close() error {
	s.cacheSaveWG.Wait()
	return s.provider.Close()
}

func (s *Service) cacheKey(req WarmRequest) string {
	var b strings.Builder
	fingerprint := s.fingerprint
	if fingerprint == "" {
		fingerprint = s.cfg.Fingerprint()
	}
	b.WriteString(fingerprint)
	b.WriteByte('\n')
	b.WriteString("contexts=")
	b.WriteString(strings.Join(req.Contexts, ","))
	b.WriteByte('\n')
	b.WriteString("namespaces=")
	b.WriteString(strings.Join(s.cfg.Kube.Namespaces, ","))
	b.WriteByte('\n')
	b.WriteString("exclude=")
	b.WriteString(strings.Join(s.cfg.Kube.ExcludeNamespaces, ","))
	b.WriteByte('\n')
	b.WriteString("kubeconfig=")
	b.WriteString(strings.Join(s.cfg.Kube.Kubeconfigs, string(os.PathListSeparator)))
	b.WriteByte('\n')
	b.WriteString("env_kubeconfig=")
	b.WriteString(os.Getenv("KUBECONFIG"))
	sum := sha256.Sum256([]byte(b.String()))
	return "pods-" + hex.EncodeToString(sum[:])[:16]
}

const idSeparator = "\x1f"

func podID(pod kube.Pod) string {
	return pod.Context + idSeparator + pod.Namespace + idSeparator + pod.Name
}

func PodIDFromRef(ref kube.PodRef) string {
	return ref.Context + idSeparator + ref.Namespace + idSeparator + ref.Name
}

func buildCandidates(pods []kube.Pod) ([]search.Candidate, map[string]int) {
	candidates := make([]search.Candidate, 0, len(pods))
	index := make(map[string]int, len(pods))
	for i := range pods {
		pod := pods[i]
		id := podID(pod)
		index[id] = i
		c := search.Candidate{ID: id}
		if pod.Ready {
			c.Boost += 0.01
		}
		if pod.Phase == "Running" {
			c.Boost += 0.01
		}
		c.Add(search.FieldPod, pod.Name)
		c.Add(search.FieldNamespace, pod.Namespace)
		c.Add(search.FieldContext, pod.Context)
		c.Add(search.FieldCluster, pod.Cluster)
		c.Add(search.FieldEnv, pod.Env)
		c.Add(search.FieldOwner, pod.OwnerName)
		if pod.Workload != pod.OwnerName {
			c.Add(search.FieldOwner, pod.Workload)
		}
		c.Add(search.FieldNode, pod.Node)
		c.Add(search.FieldPhase, pod.Phase)
		for key, value := range pod.Labels {
			if value == "" {
				continue
			}
			c.Add(search.FieldLabel, key+"="+value)
			c.Add(search.FieldLabel, value)
		}
		for _, container := range pod.Containers {
			c.Add(search.FieldContainer, container.Name)
			c.Add(search.FieldImage, container.Image)
		}
		candidates = append(candidates, c)
	}
	return candidates, index
}

func matchEnv(pattern string, env string) bool {
	for _, part := range strings.Split(pattern, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.EqualFold(part, env) || glob.Match(strings.ToLower(part), strings.ToLower(env)) {
			return true
		}
	}
	return false
}

func filterCandidates(candidates []search.Candidate, index map[string]int, pods []kube.Pod, req SearchRequest) []search.Candidate {
	if len(req.Contexts) == 0 && len(req.Namespaces) == 0 && req.Env == "" {
		return candidates
	}
	out := make([]search.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		pos, ok := index[candidate.ID]
		if !ok || pos < 0 || pos >= len(pods) {
			continue
		}
		pod := pods[pos]
		if len(req.Contexts) > 0 && !glob.MatchAny(req.Contexts, pod.Context) {
			continue
		}
		if len(req.Namespaces) > 0 && !glob.MatchAny(req.Namespaces, pod.Namespace) {
			continue
		}
		if req.Env != "" && !matchEnv(req.Env, pod.Env) {
			continue
		}
		out = append(out, candidate)
	}
	return out
}

func (s *Service) mustResolve(pod kube.Pod) config.Resolved {
	return s.cfg.Resolve(pod.Context, pod.Cluster)
}
