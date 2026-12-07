package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"mangaku/internal/source"
)

// SourceHealth is the last probe result of a source.
type SourceHealth struct {
	Status string `json:"status"` // ok | slow | down | unknown
	Ms     int64  `json:"ms"`
	At     int64  `json:"at"`
	Fails  int    `json:"fails,omitempty"` // consecutive failed probes (drives the reconnect back-off)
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
		// Las fuentes que ya tienen obras en la biblioteca se sondean siempre; el resto, por lotes rotativos.
		used := a.usedSourceIDs()
		var rest []source.Source
		for _, b := range bridge {
			if used[b.Info().ID] {
				probes = append(probes, b)
			} else {
				rest = append(rest, b)
			}
		}
		if len(rest) > 0 {
			bridgeOffset %= len(rest)
			batch := min(24, len(rest))
			for i := 0; i < batch; i++ {
				probes = append(probes, rest[(bridgeOffset+i)%len(rest)])
			}
			bridgeOffset = (bridgeOffset + batch) % len(rest)
		}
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
			a.probeOne(ctx, s, id)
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
		case <-time.After(5 * time.Minute):
		}
	}
}

// probeOne checks a single source and records its health. Consecutive failures are counted
// so the reconnect loop can back off.
func (a *App) probeOne(ctx context.Context, s source.Source, id string) {
	cctx, cancel := context.WithTimeout(source.WithAdult(ctx, true), 20*time.Second)
	defer cancel()
	t0 := time.Now()
	_, err := s.Popular(cctx, 1)
	a.recordSourceHealth(id, time.Since(t0), err)
}

// RecordSourceSuccess clears stale failures after a successful listing.
func (a *App) RecordSourceSuccess(id string, elapsed time.Duration) {
	a.recordSourceHealth(id, elapsed, nil)
}

func (a *App) recordSourceHealth(id string, elapsed time.Duration, err error) {
	if errors.Is(err, source.ErrEngineBusy) || errors.Is(err, context.Canceled) {
		return
	}
	ms := elapsed.Milliseconds()
	st := "ok"
	switch {
	case err != nil:
		st = "down"
	case ms > 6000:
		st = "slow"
	}
	a.health.mu.Lock()
	fails := 0
	if st == "down" {
		fails = a.health.m[id].Fails + 1
	}
	a.health.m[id] = SourceHealth{Status: st, Ms: ms, At: time.Now().Unix(), Fails: fails}
	a.health.mu.Unlock()
	if st == "down" {
		a.markDown(id)
	} else {
		a.clearDown(id)
	}
}

// IsDown reports whether the last probe of a source failed. Down sources are hidden from
// Explore until a reconnect attempt succeeds.
func (a *App) IsDown(id string) bool { return a.Health(id).Status == "down" }

// reconnectBackoff is how long to wait before retrying a source that failed n times in a row.
func reconnectBackoff(fails int) time.Duration {
	steps := []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 30 * time.Minute}
	if fails < 1 {
		fails = 1
	}
	if fails > len(steps) {
		fails = len(steps)
	}
	return steps[fails-1]
}

// reconnectLoop retries sources marked down, with growing intervals, until they answer again.
func (a *App) reconnectLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		now := time.Now()
		for _, src := range a.Sources.List() {
			id := src.Info().ID
			h := a.Health(id)
			if h.Status != "down" || now.Sub(time.Unix(h.At, 0)) < reconnectBackoff(h.Fails) {
				continue
			}
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				wg.Wait()
				return
			}
			wg.Add(1)
			go func(s source.Source, id string) {
				defer wg.Done()
				defer func() { <-sem }()
				a.probeOne(ctx, s, id)
				if !a.IsDown(id) {
					a.Log.Info("fuente reconectada", "fuente", id)
				}
			}(src, id)
		}
		wg.Wait()
	}
}

// usedSourceIDs returns the sources that currently own at least one title.
func (a *App) usedSourceIDs() map[string]bool {
	out := map[string]bool{}
	rows, err := a.DB.Query(`SELECT DISTINCT source FROM manga`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}
