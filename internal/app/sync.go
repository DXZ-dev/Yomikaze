package app

import (
	"context"
	"errors"
	"mangaku/internal/source"
	"slices"
	"strconv"
	"strings"
	"time"
)

func splitLangs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	slices.Sort(out)
	return out
}

const ChapterListMaxAge = 2 * time.Minute

// SyncChapters refreshes a manga's chapter list from its source. It reports
// stale=true when the stored list was served because the source is unreachable
// (offline), which keeps everything already known fully usable.
func (a *App) SyncChapters(ctx context.Context, mangaID int64, langs []string, force bool) (stale bool, err error) {
	m, err := a.GetManga(0, mangaID, nil)
	if err != nil {
		return false, err
	}
	src, err := a.source(m.Source)
	if err != nil {
		if m.ChaptersAt > 0 {
			return true, nil
		}
		return false, err
	}
	have := splitLangs(m.SyncedLangs)
	needLangs := src.Info().Kind == "api" && !slices.Equal(union(have, langs), have)
	if m.ChaptersAt > 0 && !needLangs && !force {
		if time.Since(time.Unix(m.ChaptersAt, 0)) < ChapterListMaxAge {
			return false, nil
		}
		if a.isDown(m.Source) {
			return true, nil
		}
	}
	want := union(have, langs)
	fctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	chs, err := src.Chapters(fctx, m.Ref, want)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		a.markDown(m.Source)
		if m.ChaptersAt > 0 && !needLangs {
			return true, nil
		}
		return false, err
	}
	a.clearDown(m.Source)
	if src.Info().Kind != "local" {
		chs = slices.DeleteFunc(chs, func(c source.Chapter) bool {
			return isPlaceholder(c.Number, c.Scanlator)
		})
	}

	// Remember what we already knew, to notice brand-new chapters afterwards.
	var known map[string]bool
	if m.ChaptersAt > 0 && !needLangs {
		known = map[string]bool{}
		if rows, qerr := a.DB.Query(`SELECT ref FROM chapters WHERE manga_id=?`, m.ID); qerr == nil {
			for rows.Next() {
				var r string
				if rows.Scan(&r) == nil {
					known[r] = true
				}
			}
			rows.Close()
		}
	}

	tx, err := a.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO chapters(manga_id,ref,title,number,volume,lang,scanlator,published_at,page_count)
VALUES(?,?,?,?,?,?,?,?,?)
ON CONFLICT(manga_id,ref) DO UPDATE SET title=excluded.title, number=excluded.number, volume=excluded.volume,
  lang=excluded.lang, scanlator=excluded.scanlator, published_at=excluded.published_at,
  page_count=CASE WHEN excluded.page_count>0 THEN excluded.page_count ELSE page_count END`)
	if err != nil {
		return false, err
	}
	defer stmt.Close()
	seen := make(map[string]bool, len(chs))
	for _, c := range chs {
		seen[c.Ref] = true
		if _, err := stmt.Exec(m.ID, c.Ref, c.Title, c.Number, c.Volume, c.Lang, c.Scanlator, c.PublishedAt, c.PageCount); err != nil {
			return false, err
		}
	}
	if src.Info().Kind == "local" { // files can disappear from disk
		rows, err := tx.Query(`SELECT id,ref FROM chapters WHERE manga_id=?`, m.ID)
		if err != nil {
			return false, err
		}
		var gone []int64
		for rows.Next() {
			var id int64
			var ref string
			if rows.Scan(&id, &ref) == nil && !seen[ref] {
				gone = append(gone, id)
			}
		}
		rows.Close()
		for _, id := range gone {
			if _, err := tx.Exec(`DELETE FROM chapters WHERE id=?`, id); err != nil {
				return false, err
			}
		}
	}
	if _, err := tx.Exec(`UPDATE manga SET chapters_at=?, synced_langs=? WHERE id=?`,
		time.Now().Unix(), strings.Join(want, ","), m.ID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if len(known) > 0 {
		var fresh []string
		for _, c := range chs {
			if !known[c.Ref] {
				fresh = append(fresh, c.Ref)
			}
		}
		if len(fresh) > 0 {
			a.notifyNewChapters(m.ID, fresh)
		}
	}
	return false, nil
}

// EnsureChapters is SyncChapters plus a guarantee that the caller can show
// something: with an empty database and no connection it returns the error.
func (a *App) EnsureChapters(ctx context.Context, mangaID int64, langs []string, force bool) (stale bool, err error) {
	stale, err = a.SyncChapters(ctx, mangaID, langs, force)
	if err != nil {
		var n int
		_ = a.DB.QueryRow(`SELECT COUNT(*) FROM chapters WHERE manga_id=?`, mangaID).Scan(&n)
		if n > 0 && !errors.Is(err, ErrSourceMissing) {
			return true, nil
		}
	}
	return stale, err
}

// RefreshChapterList updates the stored list without delaying the reader.
func (a *App) RefreshChapterList(mangaID int64, langs []string) {
	key := "chapter-list:" + strconv.FormatInt(mangaID, 10) + ":" + strings.Join(langs, ",")
	a.flight.DoChan(key, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return a.SyncChapters(ctx, mangaID, langs, false)
	})
}

// ---- background library updates ----

func (a *App) updateLoop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Minute):
	}
	t := time.NewTicker(a.Cfg.UpdateEvery)
	defer t.Stop()
	for {
		a.UpdateLibrary(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// UpdateLibrary re-syncs chapters of every manga that sits in some library.
func (a *App) UpdateLibrary(ctx context.Context) (updated int) {
	if !a.updRunning.CompareAndSwap(false, true) {
		return 0
	}
	defer func() { a.updRunning.Store(false); a.lastUpdate.Store(time.Now().Unix()) }()
	rows, err := a.DB.Query(`SELECT DISTINCT m.id, m.source, m.synced_langs FROM library l JOIN manga m ON m.id=l.manga_id`)
	if err != nil {
		return 0
	}
	type item struct {
		id        int64
		src, lang string
	}
	var items []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.id, &it.src, &it.lang) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		if a.isDown(it.src) {
			continue // offline: leave stored data untouched
		}
		langs := splitLangs(it.lang)
		if len(langs) == 0 {
			langs = a.Cfg.DefaultLangs
		}
		if stale, err := a.SyncChapters(ctx, it.id, langs, true); err == nil && !stale {
			updated++
		}
	}
	a.Log.Info("library update finished", "checked", len(items), "updated", updated)
	return updated
}
