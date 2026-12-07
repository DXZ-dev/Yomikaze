package app

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"mangaku/internal/config"
	"mangaku/internal/source"
)

type App struct {
	Cfg     config.Config
	DB      *sql.DB
	Sources *source.Registry
	Log     *slog.Logger

	cacheDir string
	dlDir    string

	flight      singleflight.Group
	coverSlots  chan struct{}
	readerSlots chan struct{}
	pages       pageMemo
	altMu       sync.Mutex
	alts        map[string]altEntry
	down        sync.Map // source id -> time of last network failure (circuit breaker)
	dl          *Downloader
	health      healthBook

	updRunning atomic.Bool
	lastUpdate atomic.Int64 // unix time of the last finished library check
}

func New(cfg config.Config, db *sql.DB, reg *source.Registry, log *slog.Logger) (*App, error) {
	a := &App{
		Cfg: cfg, DB: db, Sources: reg, Log: log,
		cacheDir:    filepath.Join(cfg.DataDir, "cache"),
		coverSlots:  make(chan struct{}, 4),
		readerSlots: make(chan struct{}, 2),
		dlDir:       filepath.Join(cfg.DataDir, "downloads"),
		alts:        map[string]altEntry{},
		health:      healthBook{m: map[string]SourceHealth{}},
	}
	for _, d := range []string{a.cacheDir, a.dlDir, filepath.Join(a.dlDir, "covers")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	a.dl = newDownloader(a)
	a.EnsureAdmins()
	a.FixAdultGenres()
	return a, nil
}

// Start launches background workers; they stop when ctx is cancelled.
func (a *App) Start(ctx context.Context) {
	a.dl.start(ctx, a.Cfg.DownloadWorkers)
	go a.maintenance(ctx)
	go a.healthLoop(ctx)
	go a.coverBackfillLoop(ctx)
	go a.reconnectLoop(ctx)
	go a.digestLoop(ctx)
	go a.backupLoop(ctx)
	if a.Cfg.UpdateEvery > 0 {
		go a.updateLoop(ctx)
	}
}

func (a *App) maintenance(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		a.PurgeSessions()
		a.pruneCache()
		a.pruneNotifications()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// markDown / isDown implement a tiny circuit breaker: after a network failure
// refreshes of that source are skipped for a short time so offline use stays fast.
func (a *App) markDown(srcID string)  { a.down.Store(srcID, time.Now()) }
func (a *App) clearDown(srcID string) { a.down.Delete(srcID) }
func (a *App) isDown(srcID string) bool {
	if v, ok := a.down.Load(srcID); ok {
		return time.Since(v.(time.Time)) < 45*time.Second
	}
	return false
}

func (a *App) source(id string) (source.Source, error) {
	s, ok := a.Sources.Get(id)
	if !ok {
		return nil, ErrSourceMissing
	}
	return s, nil
}
