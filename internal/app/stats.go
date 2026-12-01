package app

import (
	"context"
	"fmt"

	"github.com/SlimaineB/hop/internal/kube"
)

func (s *Service) PodStats(ctx context.Context, ref kube.PodRef) (*kube.PodStats, error) {
	provider, ok := s.provider.(kube.StatsProvider)
	if !ok {
		return nil, fmt.Errorf("pod metrics unavailable")
	}
	node := ""
	s.mu.RLock()
	snap := s.snapshot
	index := s.podIndex
	if snap != nil {
		if pos, ok := index[PodIDFromRef(ref)]; ok && pos >= 0 && pos < len(snap.Pods) {
			node = snap.Pods[pos].Node
		}
	}
	s.mu.RUnlock()
	return provider.GetPodStats(ctx, ref, node)
}
