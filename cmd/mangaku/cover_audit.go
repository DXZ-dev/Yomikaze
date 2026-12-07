package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mangaku/internal/app"
	"mangaku/internal/config"
	"mangaku/internal/db"
	"mangaku/internal/source"
)

type coverRepairItem struct {
	ID        int64
	BackupRef string
}

func auditCovers(ctx context.Context, cfg config.Config, log *slog.Logger, repairFile string) error {
	d, err := db.Open(filepath.Join(cfg.DataDir, "mangaku.db"))
	if err != nil {
		return err
	}
	defer d.Close()
	reg := source.NewRegistry(log)
	reg.Register(source.NewMangaDex())
	reg.LoadDir(cfg.SourcesDir)
	if cfg.LibraryDir != "" {
		local, err := source.NewLocal(cfg.LibraryDir)
		if err != nil {
			return err
		}
		reg.Register(local)
	}
	engineSources, err := source.DiscoverEngine(ctx, cfg.EngineURL)
	if err != nil {
		return err
	}
	reg.ReplaceGroup("sw-", engineSources)
	a, err := app.New(cfg, d, reg, log)
	if err != nil {
		return err
	}
	var ids []coverRepairItem
	if repairFile != "" {
		raw, err := os.ReadFile(repairFile)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &ids); err != nil {
			return err
		}
	} else {
		rows, err := d.QueryContext(ctx, "SELECT id FROM manga ORDER BY id DESC")
		if err != nil {
			return err
		}

		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, coverRepairItem{ID: id})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

	}
	log.Info("cover audit started", "total", len(ids))
	jobs := make(chan coverRepairItem)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done, good, missing, failed, repairedCount := 0, 0, 0, 0, 0
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			for item := range jobs {
				id := item.ID
				m, err := a.GetManga(0, id, nil)
				repaired := false
				if err == nil {
					request, cancel := context.WithTimeout(ctx, 28*time.Second)
					if repairFile == "" {
						_, err = a.CoverFile(request, m)
					} else {
						repaired, err = a.RepairCover(request, id, item.BackupRef)
					}
					cancel()
					if repairFile != "" && err != nil {
						log.Info("cover unresolved", "id", id, "source", m.Source, "reason", coverFailure(err))
					}
				}
				mu.Lock()
				done++
				if repaired {
					repairedCount++
				}
				switch {
				case err == nil:
					good++
				case errors.Is(err, app.ErrNotFound):
					missing++
				default:
					failed++
				}
				if done%100 == 0 || done == len(ids) {
					log.Info("cover audit progress", "checked", done, "total", len(ids), "available", good, "no_cover", missing, "source_error", failed, "references_repaired", repairedCount)
				}
				mu.Unlock()
			}
		})
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		jobs <- id
	}
	close(jobs)
	wg.Wait()
	return ctx.Err()
}

func coverFailure(err error) string {
	if errors.Is(err, app.ErrNotFound) {
		return "no cover from source"
	}
	if errors.Is(err, app.ErrSourceMissing) {
		return "source unavailable"
	}
	if errors.Is(err, source.ErrEngineBusy) {
		return "engine busy"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "source timed out"
	}
	for _, status := range []string{"403", "404", "410", "429", "500", "502", "503"} {
		if strings.Contains(err.Error(), status) {
			return "HTTP " + status
		}
	}
	return "unusable response"
}
