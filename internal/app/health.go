package app

import (
	"context"
	"sync"
	"time"

	"mangaku/internal/source"
)

// SourceHealth is the last probe result of a source.
type SourceHealth struct {
	Status string `json:"status"` // ok | slow | down | unknown
	Ms     int64  `json:"ms"`
	At     int64  `json:"at"`
}

type healthBook struct {
	mu sync.RWMutex
	m  map[string]SourceHealth
}

// Health returns the status for a source id ("unknown" before its first probe).
func (a *App) Health(id string) SourceHealth {
	a.health.mu.RLock()
	defer a.health.mu.RUnlock()
	if h, ok := a.health.m[id]; ok {
		return h
	}
	return SourceHealth{Status: "unknown"}
}

// probeSources checks every web source with a cheap request and records latency.
func (a *App) probeSources(ctx context.Context, bridgeOffset int) int {
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	var bridge []source.Source
	var probes []source.Source
	for _, src := range a.Sources.List() {
		if src.Info().Kind == "bridge" {
			bridge = append(bridge, src)
		} else {
			probes = append(probes, src)
		}
	}
	if len(bridge) > 0 {
		bridgeOffset %= len(bridge)
		batch := min(24, len(bridge))
		for i := 0; i < batch; i++ {
			probes = append(probes, bridge[(bridgeOffset+i)%len(bridge)])
		}
		bridgeOffset = (bridgeOffset + batch) % len(bridge)
	}
	for _, s := range probes {
		info := s.Info()
		if info.Kind == "local" || info.BaseURL == "" {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return bridgeOffset
		}
		wg.Add(1)
		go func(s source.Source, id string) {
			defer wg.Done()
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(source.WithAdult(ctx, true), 20*time.Second)
			defer cancel()
			t0 := time.Now()
			_, err := s.Popular(cctx, 1)
			ms := time.Since(t0).Milliseconds()
			st := "ok"
			switch {
			case err != nil:
				st = "down"
			case ms > 6000:
				st = "slow"
			}
			a.health.mu.Lock()
			a.health.m[id] = SourceHealth{Status: st, Ms: ms, At: time.Now().Unix()}
			a.health.mu.Unlock()
			if st == "down" {
				a.markDown(id)
			} else {
				a.clearDown(id)
			}
		}(s, info.ID)
	}
	wg.Wait()
	return bridgeOffset
}

func (a *App) healthLoop(ctx context.Context) {
	select {
	case <-time.After(20 * time.Second):
	case <-ctx.Done():
		return
	}
	bridgeOffset := 0
	for {
		bridgeOffset = a.probeSources(ctx, bridgeOffset)
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Minute):
		}
	}
}
