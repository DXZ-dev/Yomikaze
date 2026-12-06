package app

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Downloader keeps chapters on the server's disk so they can be read with no
// internet access. The queue lives in SQLite, so it survives restarts.
type Downloader struct {
	a      *App
	wake   chan struct{}
	mu     sync.Mutex
	cancel map[int64]context.CancelFunc
}

func newDownloader(a *App) *Downloader {
	return &Downloader{a: a, wake: make(chan struct{}, 64), cancel: map[int64]context.CancelFunc{}}
}

func (d *Downloader) start(ctx context.Context, workers int) {
	if workers < 1 {
		workers = 1
	}
	// Anything that was in flight when the server stopped goes back to the queue.
	_, _ = d.a.DB.Exec(`UPDATE downloads SET status='queued' WHERE status='downloading'`)
	for i := 0; i < workers; i++ {
		go d.worker(ctx)
	}
	d.poke()
}

func (d *Downloader) poke() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Downloader) claim() (int64, bool) {
	var id int64
	err := d.a.DB.QueryRow(`UPDATE downloads SET status='downloading', error='', updated_at=?
WHERE chapter_id=(SELECT chapter_id FROM downloads WHERE status='queued' ORDER BY updated_at, chapter_id LIMIT 1)
RETURNING chapter_id`, time.Now().Unix()).Scan(&id)
	return id, err == nil
}

func (d *Downloader) worker(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		id, ok := d.claim()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-d.wake:
			case <-time.After(15 * time.Second):
			}
			continue
		}
		d.run(ctx, id)
	}
}

func (d *Downloader) setStatus(id int64, status string, pages, total int, errMsg string) {
	_, _ = d.a.DB.Exec(`UPDATE downloads SET status=?, pages=?, total=?, error=?, updated_at=? WHERE chapter_id=?`,
		status, pages, total, errMsg, time.Now().Unix(), id)
}

func (d *Downloader) run(parent context.Context, id int64) {
	a := d.a
	ctx, cancel := context.WithCancel(parent)
	d.mu.Lock()
	d.cancel[id] = cancel
	d.mu.Unlock()
	defer func() {
		cancel()
		d.mu.Lock()
		delete(d.cancel, id)
		d.mu.Unlock()
	}()

	fail := func(err error) {
		if ctx.Err() == nil {
			a.Log.Warn("download failed", "chapter", id, "err", err)
			var pages int
			_ = a.DB.QueryRow(`SELECT pages FROM downloads WHERE chapter_id=?`, id).Scan(&pages)
			d.setStatus(id, "error", pages, 0, err.Error())
		}
	}
	c, err := a.GetChapter(0, id)
	if err != nil {
		return
	}
	m, err := a.GetManga(0, c.MangaID, nil)
	if err != nil {
		return
	}
	src, err := a.source(m.Source)
	if err != nil {
		fail(err)
		return
	}
	pctx, pcancel := context.WithTimeout(ctx, 40*time.Second)
	refs, err := src.Pages(pctx, c.Ref)
	pcancel()
	if err != nil {
		fail(err)
		return
	}
	dir := a.chapterDir(id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(err)
		return
	}
	d.setStatus(id, "downloading", 0, len(refs), "")
	for i, ref := range refs {
		base := filepath.Join(dir, fmt.Sprintf("%04d", i))
		if globOne(base+".*") == "" {
			ictx, icancel := context.WithTimeout(ctx, 60*time.Second)
			_, err := a.fetchTo(ictx, m.Source, ref, base)
			icancel()
			if err != nil {
				fail(fmt.Errorf("página %d: %w", i+1, err))
				return
			}
		}
		if i%3 == 2 || i == len(refs)-1 {
			d.setStatus(id, "downloading", i+1, len(refs), "")
		}
	}
	_, _ = a.DB.Exec(`UPDATE chapters SET page_count=? WHERE id=?`, len(refs), id)
	a.saveCover(ctx, m)
	d.setStatus(id, "done", len(refs), len(refs), "")
	a.Log.Info("chapter downloaded", "chapter", id, "pages", len(refs), "manga", m.Title)
}

// EnqueueDownload queues chapters; already finished or running ones are left alone.
// Local-library chapters are skipped: they already live on this disk.
func (a *App) EnqueueDownload(chapterIDs []int64) (queued int, err error) {
	now := time.Now().Unix()
	for _, id := range chapterIDs {
		var src string
		if err := a.DB.QueryRow(`SELECT m.source FROM chapters c JOIN manga m ON m.id=c.manga_id WHERE c.id=?`, id).Scan(&src); err != nil || src == "local" {
			continue
		}
		res, err := a.DB.Exec(`INSERT INTO downloads(chapter_id,status,pages,total,error,updated_at) VALUES(?,'queued',0,0,'',?)
ON CONFLICT(chapter_id) DO UPDATE SET status='queued', error='', updated_at=excluded.updated_at WHERE status='error'`, id, now)
		if err != nil {
			return queued, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			queued++
			a.dl.poke()
		}
	}
	return queued, nil
}

// DeleteDownload cancels a running download and removes its files.
func (a *App) DeleteDownload(chapterID int64) error {
	a.dl.mu.Lock()
	if cancel, ok := a.dl.cancel[chapterID]; ok {
		cancel()
	}
	a.dl.mu.Unlock()
	if _, err := a.DB.Exec(`DELETE FROM downloads WHERE chapter_id=?`, chapterID); err != nil {
		return err
	}
	return os.RemoveAll(a.chapterDir(chapterID))
}

type DownloadedManga struct {
	Manga    *Manga    `json:"manga"`
	Chapters []Chapter `json:"chapters"`
}

// ListDownloads returns every manga with downloaded/queued chapters.
func (a *App) ListDownloads(userID int64, allowAdult bool, langs []string) ([]DownloadedManga, error) {
	rows, err := a.DB.Query(`SELECT c.manga_id, c.id FROM downloads d JOIN chapters c ON c.id=d.chapter_id
JOIN manga m ON m.id=c.manga_id WHERE (?=1 OR m.adult=0) ORDER BY c.manga_id, c.number DESC`, boolInt(allowAdult))
	if err != nil {
		return nil, err
	}
	type pair struct{ mid, cid int64 }
	var ps []pair
	for rows.Next() {
		var p pair
		if rows.Scan(&p.mid, &p.cid) == nil {
			ps = append(ps, p)
		}
	}
	rows.Close()
	byManga := map[int64]*DownloadedManga{}
	var order []int64
	for _, p := range ps {
		dm := byManga[p.mid]
		if dm == nil {
			m, err := a.GetManga(userID, p.mid, langs)
			if err != nil {
				continue
			}
			dm = &DownloadedManga{Manga: m, Chapters: []Chapter{}}
			byManga[p.mid] = dm
			order = append(order, p.mid)
		}
		if c, err := a.GetChapter(userID, p.cid); err == nil {
			dm.Chapters = append(dm.Chapters, *c)
		}
	}
	out := make([]DownloadedManga, 0, len(order))
	for _, id := range order {
		out = append(out, *byManga[id])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Manga.Title < out[j].Manga.Title })
	return out, nil
}

// WriteCBZ streams a chapter as a CBZ archive (pages fetched/cached as needed).
func (a *App) WriteCBZ(ctx context.Context, w io.Writer, c *Chapter, m *Manga) error {
	n, err := a.PageCount(ctx, c, m)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	for i := 0; i < n; i++ {
		p, err := a.PageFile(ctx, c, m, i)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		ew, err := zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%04d%s", i+1, filepath.Ext(p)), Method: zip.Store})
		if err == nil {
			_, err = io.Copy(ew, f)
		}
		f.Close()
		if err != nil {
			return err
		}
	}
	return zw.Close()
}
