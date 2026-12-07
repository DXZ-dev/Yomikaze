package app

import (
	"context"
	"sync"
	"time"
)

// coverBackfillLoop rellena en segundo plano las portadas y detalles que quedaron vacíos
// (por ejemplo tras cambiar de motor de extensiones), poco a poco para no saturar las fuentes.
func (a *App) coverBackfillLoop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(45 * time.Second):
	}
	for {
		n := a.backfillCovers(ctx, 60)
		wait := 20 * time.Minute
		if n > 0 {
			wait = 20 * time.Second // aún queda trabajo: sigue enseguida
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// backfillCovers procesa hasta limit obras sin portada, como mucho 3 a la vez y una por fuente en cada tanda.
func (a *App) backfillCovers(ctx context.Context, limit int) int {
	rows, err := a.DB.Query(`SELECT id, source FROM manga WHERE (cover_ref='' OR cover_ref='-') AND details_at < ? AND source<>'local' ORDER BY id DESC LIMIT ?`, time.Now().Add(-24*time.Hour).Unix(), limit*4)
	if err != nil {
		return 0
	}
	type item struct {
		id  int64
		src string
	}
	var todo []item
	perSrc := map[string]int{}
	for rows.Next() {
		var it item
		if rows.Scan(&it.id, &it.src) == nil && perSrc[it.src] < 3 && !a.isDown(it.src) && len(todo) < limit {
			perSrc[it.src]++
			todo = append(todo, it)
		}
	}
	rows.Close()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 1)
	done := 0
	var mu sync.Mutex
	for _, it := range todo {
		wg.Add(1)
		sem <- struct{}{}
		go func(it item) {
			defer wg.Done()
			defer func() { <-sem }()
			m, err := a.GetManga(0, it.id, nil)
			if err != nil || m == nil {
				return
			}
			if a.EnsureDetails(ctx, m, true) == nil && m.DetailsAt >= time.Now().Add(-time.Minute).Unix() {
				mu.Lock()
				done++
				mu.Unlock()
			}
			// si la fuente no da portada, se marca para no insistir cada vez
			_, _ = a.DB.Exec(`UPDATE manga SET cover_ref='-' WHERE id=? AND cover_ref='' AND details_at>=?`, it.id, time.Now().Add(-time.Minute).Unix())
		}(it)
	}
	wg.Wait()
	return done
}
