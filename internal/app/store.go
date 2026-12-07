package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"mangaku/internal/source"
)

var ErrSourceMissing = errors.New("la fuente no está instalada o está desactivada")

// ---------- manga ----------

func (a *App) UpsertManga(src string, m source.Manga) (int64, error) {
	if m.Ref == "" || strings.TrimSpace(m.Title) == "" {
		return 0, errors.New("manga without ref/title")
	}
	adult := m.Adult
	if s, ok := a.Sources.Get(src); ok && s.Info().Adult {
		adult = true
	}
	if adultGenre(m.Genres) {
		adult = true
	}
	genres, _ := json.Marshal(m.Genres)
	if m.Genres == nil {
		genres = []byte("[]")
	}
	var id int64
	err := a.DB.QueryRow(`
INSERT INTO manga(source,ref,title,cover_ref,description,author,artist,status,genres,adult)
VALUES(?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(source,ref) DO UPDATE SET
  title=excluded.title,
  cover_ref=COALESCE(NULLIF(excluded.cover_ref,''),cover_ref),
  description=COALESCE(NULLIF(excluded.description,''),description),
  author=COALESCE(NULLIF(excluded.author,''),author),
  artist=COALESCE(NULLIF(excluded.artist,''),artist),
  status=COALESCE(NULLIF(excluded.status,''),status),
  genres=CASE WHEN excluded.genres<>'[]' THEN excluded.genres ELSE genres END,
  adult=excluded.adult
RETURNING id`,
		src, m.Ref, strings.TrimSpace(m.Title), m.Cover, m.Description, m.Author, m.Artist, m.Status, string(genres), boolInt(adult)).Scan(&id)
	return id, err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// mangaSelect returns the shared SELECT ... FROM ... JOIN prefix plus its args.
func mangaSelect(userID int64, langs []string) (string, []any) {
	lc, largs := langClause("c.lang", langs)
	q := `SELECT m.id,m.source,m.ref,m.title,m.cover_ref,m.description,m.author,m.artist,m.status,m.genres,m.adult,
  m.details_at,m.chapters_at,m.synced_langs,
  COALESCE(l.zone,''),
  (SELECT COUNT(*) FROM chapters c WHERE c.manga_id=m.id AND ` + lc + ` AND ` + visibleChapterSQL + `
     AND NOT EXISTS(SELECT 1 FROM progress p WHERE p.user_id=? AND p.chapter_id=c.id AND p.read=1)),
  (SELECT COUNT(*) FROM downloads d JOIN chapters c ON c.id=d.chapter_id WHERE c.manga_id=m.id AND d.status='done')
FROM manga m LEFT JOIN library l ON l.manga_id=m.id AND l.user_id=? `
	args := append(append([]any{}, largs...), userID, userID)
	return q, args
}

func (a *App) scanManga(rows interface{ Scan(...any) error }) (*Manga, error) {
	var m Manga
	var genres string
	var adult int
	err := rows.Scan(&m.ID, &m.Source, &m.Ref, &m.Title, &m.CoverRef, &m.Description, &m.Author, &m.Artist, &m.Status,
		&genres, &adult, &m.DetailsAt, &m.ChaptersAt, &m.SyncedLangs, &m.Zone, &m.Unread, &m.Downloaded)
	if err != nil {
		return nil, err
	}
	m.Adult = adult == 1
	m.InLibrary = m.Zone != ""
	_ = json.Unmarshal([]byte(genres), &m.Genres)
	if m.Genres == nil {
		m.Genres = []string{}
	}
	if m.CoverRef != "-" || m.Source == "local" {
		m.Cover = fmt.Sprintf("/api/manga/%d/cover", m.ID)
	}
	if s, ok := a.Sources.Get(m.Source); ok {
		m.SourceName = s.Info().Name
	} else {
		m.SourceName = m.Source
	}
	return &m, nil
}

func (a *App) GetManga(userID, id int64, langs []string) (*Manga, error) {
	q, args := mangaSelect(userID, langs)
	row := a.DB.QueryRow(q+`WHERE m.id=?`, append(args, id)...)
	m, err := a.scanManga(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

// StoreListing upserts a source listing and returns DB-backed manga in order.
func (a *App) StoreListing(userID int64, src string, items []source.Manga, langs []string) ([]*Manga, error) {
	out := make([]*Manga, 0, len(items))
	seen := map[int64]bool{}
	for _, it := range items {
		id, err := a.listingMangaID(src, it)
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true
		m, err := a.GetManga(userID, id, langs)
		if err != nil {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// Cached source listings often repeat identical metadata. Resolve unchanged rows
// with a read so concurrent readers do not all queue for SQLite's writer.
func (a *App) listingMangaID(src string, m source.Manga) (int64, error) {
	adult := m.Adult || adultGenre(m.Genres)
	if provider, ok := a.Sources.Get(src); ok && provider.Info().Adult {
		adult = true
	}
	genres := ""
	if len(m.Genres) > 0 {
		data, _ := json.Marshal(m.Genres)
		genres = string(data)
	}
	var id int64
	err := a.DB.QueryRow(`SELECT id FROM manga WHERE source=? AND ref=? AND title=? AND adult=?
      AND (?='' OR cover_ref=?) AND (?='' OR description=?) AND (?='' OR author=?) AND (?='' OR artist=?)
      AND (?='' OR status=?) AND (?='' OR genres=?)`, src, m.Ref, strings.TrimSpace(m.Title), boolInt(adult),
		m.Cover, m.Cover, m.Description, m.Description, m.Author, m.Author, m.Artist, m.Artist, m.Status, m.Status, genres, genres).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	return a.UpsertManga(src, m)
}

// EnsureDetails refreshes details from the source when they are missing or
// older than a day. Network failures are tolerated if we already have data.
func (a *App) EnsureDetails(ctx context.Context, m *Manga, force bool) error {
	fresh := m.DetailsAt > 0 && time.Since(time.Unix(m.DetailsAt, 0)) < 24*time.Hour
	if fresh && !force {
		return nil
	}
	if a.isDown(m.Source) {
		return nil
	}
	// Whatever the listing stored (title, cover) is enough to show the manga, so
	// an unreachable or uninstalled source is never fatal here: this is what keeps
	// downloaded manga openable with no internet.
	src, err := a.source(m.Source)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	d, err := src.Details(ctx, m.Ref)
	if err != nil {
		a.markDown(m.Source)
		return nil
	}
	a.clearDown(m.Source)
	d.Ref = m.Ref
	if strings.TrimSpace(d.Title) == "" { // algunas fuentes no devuelven el título al pedir los detalles
		d.Title = m.Title
	}
	if _, err := a.UpsertManga(m.Source, d); err != nil {
		return err
	}
	_, err = a.DB.Exec(`UPDATE manga SET details_at=? WHERE id=?`, time.Now().Unix(), m.ID)
	if err == nil {
		m.DetailsAt = time.Now().Unix()
		if d.Cover != "" {
			m.CoverRef = d.Cover
		}
	}
	return err
}

// ---------- library ----------

func zoneFor(adult bool) string {
	if adult {
		return "adult"
	}
	return "normal"
}

func (a *App) AddToLibrary(userID, mangaID int64) (string, error) {
	var adult int
	if err := a.DB.QueryRow(`SELECT adult FROM manga WHERE id=?`, mangaID).Scan(&adult); err != nil {
		return "", ErrNotFound
	}
	zone := zoneFor(adult == 1)
	_, err := a.DB.Exec(`INSERT INTO library(user_id,manga_id,zone,added_at) VALUES(?,?,?,?)
		ON CONFLICT(user_id,manga_id) DO NOTHING`, userID, mangaID, zone, time.Now().Unix())
	return zone, err
}

// MoveZone lets a user manually file a manga under the normal or +18 zone.
func (a *App) MoveZone(userID, mangaID int64, zone string) error {
	if zone != "normal" && zone != "adult" {
		return errors.New("zona inválida")
	}
	res, err := a.DB.Exec(`UPDATE library SET zone=? WHERE user_id=? AND manga_id=?`, zone, userID, mangaID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (a *App) RemoveFromLibrary(userID, mangaID int64) error {
	_, err := a.DB.Exec(`DELETE FROM library WHERE user_id=? AND manga_id=?`, userID, mangaID)
	return err
}

// ListLibrary returns the user's library for one zone ("normal" or "adult").
func (a *App) ListLibrary(userID int64, zone string, langs []string) ([]*Manga, error) {
	q, args := mangaSelect(userID, langs)
	rows, err := a.DB.Query(q+`WHERE l.user_id=? AND l.zone=? ORDER BY m.title COLLATE NOCASE`, append(args, userID, zone)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Manga{}
	for rows.Next() {
		m, err := a.scanManga(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	a.fillContinuity(userID, zone, out, langs)
	return out, nil
}

// ---------- chapters ----------

// These numbers are the synthetic responses sent by this provider. Preserve
// stored rows and files, but exclude the placeholders from chapter listings.
const templePlaceholderMin = 9998000
const visibleChapterSQL = `NOT (c.number >= 9998000 AND lower(trim(c.scanlator)) = 'temple scan')`

func isPlaceholder(number float64, scanlator string) bool {
	return number >= templePlaceholderMin && strings.EqualFold(strings.TrimSpace(scanlator), "Temple Scan")
}

func (c Chapter) IsPlaceholder() bool {
	return isPlaceholder(c.Number, c.Scanlator)
}

func (a *App) ListChapters(userID, mangaID int64, langs []string) ([]Chapter, error) {
	lc, largs := langClause("c.lang", langs)
	q := `SELECT c.id,c.manga_id,c.ref,c.title,c.number,c.volume,c.lang,c.scanlator,c.published_at,c.page_count,
  COALESCE(p.page,0),COALESCE(p.read,0),COALESCE(d.status,''),COALESCE(d.pages,0),COALESCE(d.total,0)
FROM chapters c
LEFT JOIN progress p ON p.chapter_id=c.id AND p.user_id=?
LEFT JOIN downloads d ON d.chapter_id=c.id
WHERE c.manga_id=? AND ` + lc + ` AND ` + visibleChapterSQL + ` ORDER BY c.number DESC, c.published_at DESC, c.id DESC`
	rows, err := a.DB.Query(q, append([]any{userID, mangaID}, largs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chapter{}
	for rows.Next() {
		c, err := scanChapter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func scanChapter(r interface{ Scan(...any) error }) (*Chapter, error) {
	var c Chapter
	var read int
	err := r.Scan(&c.ID, &c.MangaID, &c.Ref, &c.Title, &c.Number, &c.Volume, &c.Lang, &c.Scanlator, &c.PublishedAt,
		&c.PageCount, &c.Page, &read, &c.Download, &c.DlPages, &c.DlTotal)
	c.Read = read == 1
	return &c, err
}

func (a *App) GetChapter(userID, id int64) (*Chapter, error) {
	row := a.DB.QueryRow(`SELECT c.id,c.manga_id,c.ref,c.title,c.number,c.volume,c.lang,c.scanlator,c.published_at,c.page_count,
  COALESCE(p.page,0),COALESCE(p.read,0),COALESCE(d.status,''),COALESCE(d.pages,0),COALESCE(d.total,0)
FROM chapters c LEFT JOIN progress p ON p.chapter_id=c.id AND p.user_id=? LEFT JOIN downloads d ON d.chapter_id=c.id
WHERE c.id=?`, userID, id)
	c, err := scanChapter(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// Neighbors returns the previous/next chapter ids (reading order) for a chapter.
func (a *App) Neighbors(c *Chapter, langs []string) (prev, next int64) {
	lc, largs := langClause("c.lang", langs)
	rows, err := a.DB.Query(`SELECT c.id FROM chapters c WHERE c.manga_id=? AND `+lc+` AND `+visibleChapterSQL+` ORDER BY c.number ASC, c.published_at ASC, c.id ASC`,
		append([]any{c.MangaID}, largs...)...)
	if err != nil {
		return
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	for i, id := range ids {
		if id == c.ID {
			if i > 0 {
				prev = ids[i-1]
			}
			if i+1 < len(ids) {
				next = ids[i+1]
			}
		}
	}
	return
}

// ---------- progress ----------

func (a *App) SetProgress(userID, chapterID int64, page int, read bool) error {
	if page < 0 {
		page = 0
	}
	_, err := a.DB.Exec(`INSERT INTO progress(user_id,chapter_id,page,read,updated_at) VALUES(?,?,?,?,?)
		ON CONFLICT(user_id,chapter_id) DO UPDATE SET page=excluded.page, read=MAX(read,excluded.read), updated_at=excluded.updated_at`,
		userID, chapterID, page, boolInt(read), time.Now().Unix())
	if err == nil { // reading something from the "to read" shelf moves it to "reading"
		_, _ = a.DB.Exec(`UPDATE library SET status='auto' WHERE user_id=? AND status='plan'
AND manga_id=(SELECT manga_id FROM chapters WHERE id=?)`, userID, chapterID)
		if read {
			go a.smartDownloads(userID, chapterID)
		}
	}
	return err
}

// RememberReaderFallback ties two exact copies of a chapter in this user's history.
func (a *App) RememberReaderFallback(userID, originID, backupID int64) error {
	_, err := a.DB.Exec(`
INSERT OR IGNORE INTO reader_fallback(user_id,origin_id,backup_id)
SELECT ?, origin.id, backup.id
FROM chapters origin JOIN manga om ON om.id=origin.manga_id
JOIN chapters backup ON backup.id=? JOIN manga bm ON bm.id=backup.manga_id
WHERE origin.id=? AND om.source<>bm.source AND origin.number=backup.number
  AND lower(trim(om.title))=lower(trim(bm.title))
  AND (trim(om.author)='' OR trim(bm.author)='' OR lower(trim(om.author))=lower(trim(bm.author)))
`, userID, backupID, originID)
	return err
}

// SetRead marks chapters read/unread in bulk (explicit toggle, may unset).
func (a *App) SetRead(userID int64, chapterIDs []int64, read bool) error {
	tx, err := a.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	for _, id := range chapterIDs {
		if _, err := tx.Exec(`INSERT INTO progress(user_id,chapter_id,page,read,updated_at) VALUES(?,?,0,?,?)
			ON CONFLICT(user_id,chapter_id) DO UPDATE SET read=excluded.read, page=CASE WHEN excluded.read=0 THEN 0 ELSE page END, updated_at=excluded.updated_at`,
			userID, id, boolInt(read), now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type HistoryItem struct {
	MangaID       int64   `json:"mangaId"`
	Title         string  `json:"title"`
	Cover         string  `json:"cover"`
	Adult         bool    `json:"adult"`
	ChapterID     int64   `json:"chapterId"`
	ChapterTitle  string  `json:"chapterTitle"`
	ChapterNumber float64 `json:"chapterNumber"`
	Page          int     `json:"page"`
	Read          bool    `json:"read"`
	UpdatedAt     int64   `json:"updatedAt"`
}

func (a *App) History(userID int64, allowAdult bool, limit int) ([]HistoryItem, error) {
	rows, err := a.DB.Query(`
WITH visible AS (
 SELECT p.user_id,p.chapter_id,p.page,p.read,p.updated_at,m.id,m.title,m.cover_ref,m.source,m.adult,c.title AS chapter_title,c.number
 FROM progress p JOIN chapters c ON c.id=p.chapter_id JOIN manga m ON m.id=c.manga_id
 WHERE p.user_id=? AND (?=1 OR m.adult=0)
), latest AS (
 SELECT v.*, row_number() OVER(PARTITION BY v.id ORDER BY v.updated_at DESC,v.chapter_id DESC) AS rank
 FROM visible v
)
SELECT id,title,cover_ref,source,adult,chapter_id,chapter_title,number,page,read,updated_at
FROM latest v WHERE rank=1
 AND NOT EXISTS (
   SELECT 1 FROM reader_fallback f JOIN visible backup ON backup.chapter_id=f.backup_id
   WHERE f.user_id=v.user_id AND f.origin_id=v.chapter_id AND backup.updated_at>=v.updated_at
 ) AND NOT EXISTS (
   SELECT 1 FROM reader_fallback f JOIN visible origin ON origin.chapter_id=f.origin_id
   WHERE f.user_id=v.user_id AND f.backup_id=v.chapter_id AND origin.updated_at>v.updated_at
 )
ORDER BY updated_at DESC,chapter_id DESC LIMIT ?
`, userID, boolInt(allowAdult), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryItem{}
	for rows.Next() {
		var h HistoryItem
		var coverRef, src string
		var adult, read int
		if err := rows.Scan(&h.MangaID, &h.Title, &coverRef, &src, &adult, &h.ChapterID, &h.ChapterTitle, &h.ChapterNumber, &h.Page, &read, &h.UpdatedAt); err != nil {
			return nil, err
		}
		h.Adult, h.Read = adult == 1, read == 1
		if coverRef != "" || src == "local" {
			h.Cover = fmt.Sprintf("/api/manga/%d/cover", h.MangaID)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// adultGenre marks explicitly sexual genres as +18 even when the source itself is not flagged adult.
func adultGenre(genres []string) bool {
	for _, g := range genres {
		switch strings.ToLower(strings.TrimSpace(g)) {
		case "hentai", "smut", "erotica", "adult", "pornographic", "sexual violence", "ecchi +18", "mature +18", "yaoi +18", "doujinshi +18":
			return true
		}
	}
	return false
}

// FixAdultGenres flags already stored manga whose genres are explicitly adult.
func (a *App) FixAdultGenres() {
	_, _ = a.DB.Exec(`UPDATE manga SET adult=1 WHERE adult=0 AND (lower(genres) LIKE '%"hentai"%' OR lower(genres) LIKE '%"smut"%' OR lower(genres) LIKE '%"erotica"%' OR lower(genres) LIKE '%"adult"%' OR lower(genres) LIKE '%"pornographic"%' OR lower(genres) LIKE '%"sexual violence"%')`)
}
