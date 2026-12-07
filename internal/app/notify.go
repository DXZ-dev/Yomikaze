package app

import (
	"database/sql"
	"fmt"
	"time"
)

// Notification states shown to the reader: new → read → archived.
const (
	NotifNew      = "new"
	NotifRead     = "read"
	NotifArchived = "archived"
)

type Notification struct {
	ID         int64   `json:"id"`
	MangaID    int64   `json:"mangaId"`
	ChapterID  int64   `json:"chapterId"`
	Title      string  `json:"title"`
	Cover      string  `json:"cover"`
	Source     string  `json:"sourceName"`
	Adult      bool    `json:"adult"`
	Count      int     `json:"count"`
	FirstNum   float64 `json:"firstNumber"`
	LastNum    float64 `json:"lastNumber"`
	State      string  `json:"state"`
	CreatedAt  int64   `json:"createdAt"`
	UpdatedAt  int64   `json:"updatedAt"`
	Downloaded bool    `json:"downloaded"`
}

type NotifCounts struct {
	New      int `json:"new"`
	Read     int `json:"read"`
	Archived int `json:"archived"`
}

// notifyNewChapters records "new chapters" for every user that follows the title
// (and wants notifications), merging with an unread notification of the same title.
func (a *App) notifyNewChapters(mangaID int64, refs []string) {
	set := map[string]bool{}
	for _, r := range refs {
		set[r] = true
	}
	type ch struct {
		id   int64
		num  float64
		lang string
	}
	var fresh []ch
	rows, err := a.DB.Query(`SELECT id, ref, number, lang FROM chapters WHERE manga_id=?`, mangaID)
	if err != nil {
		return
	}
	for rows.Next() {
		var c ch
		var ref string
		if rows.Scan(&c.id, &ref, &c.num, &c.lang) == nil && set[ref] {
			fresh = append(fresh, c)
		}
	}
	rows.Close()
	if len(fresh) == 0 {
		return
	}
	urows, err := a.DB.Query(`SELECT user_id, notify, auto_dl FROM library WHERE manga_id=?`, mangaID)
	if err != nil {
		return
	}
	type follower struct {
		uid          int64
		notify, auto bool
	}
	var fs []follower
	for urows.Next() {
		var f follower
		var n, d int
		if urows.Scan(&f.uid, &n, &d) == nil {
			f.notify, f.auto = n == 1, d == 1
			fs = append(fs, f)
		}
	}
	urows.Close()
	now := time.Now().Unix()
	for _, f := range fs {
		langs := a.GetPrefs(f.uid).Langs(a.Cfg.DefaultLangs)
		var mine []ch
		for _, c := range fresh {
			if c.lang == "" || contains(langs, c.lang) {
				mine = append(mine, c)
			}
		}
		if len(mine) == 0 {
			continue
		}
		first, last := mine[0], mine[0]
		for _, c := range mine {
			if c.num < first.num {
				first = c
			}
			if c.num > last.num {
				last = c
			}
		}
		if f.auto && a.IsAdmin(f.uid) {
			ids := make([]int64, len(mine))
			for i, c := range mine {
				ids[i] = c.id
			}
			if _, err := a.EnqueueDownload(ids); err != nil {
				a.Log.Warn("auto download", "err", err)
			}
		}
		if !f.notify {
			continue
		}
		var id, cnt int64
		var fn, ln float64
		err := a.DB.QueryRow(`SELECT id,count,first_num,last_num FROM notifications WHERE user_id=? AND manga_id=? AND state='new'`,
			f.uid, mangaID).Scan(&id, &cnt, &fn, &ln)
		switch {
		case err == nil:
			// Merge into the unread notification; point "Leer" at the earliest new chapter.
			if first.num < fn {
				fn = first.num
				_, _ = a.DB.Exec(`UPDATE notifications SET chapter_id=? WHERE id=?`, first.id, id)
			}
			if last.num > ln {
				ln = last.num
			}
			_, _ = a.DB.Exec(`UPDATE notifications SET count=?, first_num=?, last_num=?, updated_at=? WHERE id=?`,
				cnt+int64(len(mine)), fn, ln, now, id)
		case err == sql.ErrNoRows:
			_, _ = a.DB.Exec(`INSERT INTO notifications(user_id,manga_id,chapter_id,count,first_num,last_num,state,created_at,updated_at)
VALUES(?,?,?,?,?,?,'new',?,?)`, f.uid, mangaID, first.id, len(mine), first.num, last.num, now, now)
		}
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// Notifications lists a user's notifications in one state ("" = every state).
func (a *App) Notifications(userID int64, state string, allowAdult bool, limit, offset int) ([]Notification, error) {
	q := `SELECT n.id,n.manga_id,n.chapter_id,m.title,m.source,m.adult,n.count,n.first_num,n.last_num,n.state,n.created_at,n.updated_at,
  EXISTS(SELECT 1 FROM downloads d WHERE d.chapter_id=n.chapter_id AND d.status='done')
FROM notifications n JOIN manga m ON m.id=n.manga_id WHERE n.user_id=?`
	args := []any{userID}
	if state != "" {
		q += ` AND n.state=?`
		args = append(args, state)
	}
	if !allowAdult {
		q += ` AND m.adult=0 AND NOT EXISTS(SELECT 1 FROM library l WHERE l.user_id=n.user_id AND l.manga_id=n.manga_id AND l.zone='adult')`
	}
	q += ` ORDER BY n.updated_at DESC, n.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := a.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		var adult, dl int
		var src string
		if err := rows.Scan(&n.ID, &n.MangaID, &n.ChapterID, &n.Title, &src, &adult, &n.Count, &n.FirstNum, &n.LastNum, &n.State, &n.CreatedAt, &n.UpdatedAt, &dl); err != nil {
			return nil, err
		}
		n.Adult, n.Downloaded = adult == 1, dl == 1
		n.Cover = fmt.Sprintf("/api/manga/%d/cover", n.MangaID)
		if s, ok := a.Sources.Get(src); ok {
			n.Source = s.Info().Name
		} else {
			n.Source = src
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (a *App) NotificationCounts(userID int64, allowAdult bool) NotifCounts {
	var c NotifCounts
	q := `SELECT n.state, COUNT(*) FROM notifications n JOIN manga m ON m.id=n.manga_id WHERE n.user_id=?`
	if !allowAdult {
		q += ` AND m.adult=0 AND NOT EXISTS(SELECT 1 FROM library l WHERE l.user_id=n.user_id AND l.manga_id=n.manga_id AND l.zone='adult')`
	}
	rows, err := a.DB.Query(q+` GROUP BY n.state`, userID)
	if err != nil {
		return c
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if rows.Scan(&st, &n) == nil {
			switch st {
			case NotifNew:
				c.New = n
			case NotifRead:
				c.Read = n
			case NotifArchived:
				c.Archived = n
			}
		}
	}
	return c
}

func validNotifState(s string) bool { return s == NotifNew || s == NotifRead || s == NotifArchived }

// SetNotificationState moves one notification between states.
func (a *App) SetNotificationState(userID, id int64, state string) error {
	if !validNotifState(state) {
		return fmt.Errorf("estado no válido")
	}
	res, err := a.DB.Exec(`UPDATE notifications SET state=? WHERE id=? AND user_id=?`, state, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// BulkNotifications applies an action to many notifications at once.
// Actions: read_all (new→read), archive_read (read→archived), archive_all (new+read→archived),
// restore_all (archived→read), clear_archived (delete archived).
func (a *App) BulkNotifications(userID int64, action string) (int64, error) {
	var q string
	switch action {
	case "read_all":
		q = `UPDATE notifications SET state='read' WHERE user_id=? AND state='new'`
	case "archive_read":
		q = `UPDATE notifications SET state='archived' WHERE user_id=? AND state='read'`
	case "archive_all":
		q = `UPDATE notifications SET state='archived' WHERE user_id=? AND state IN ('new','read')`
	case "restore_all":
		q = `UPDATE notifications SET state='read' WHERE user_id=? AND state='archived'`
	case "clear_archived":
		q = `DELETE FROM notifications WHERE user_id=? AND state='archived'`
	default:
		return 0, fmt.Errorf("acción desconocida")
	}
	res, err := a.DB.Exec(q, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (a *App) DeleteNotification(userID, id int64) error {
	_, err := a.DB.Exec(`DELETE FROM notifications WHERE id=? AND user_id=?`, id, userID)
	return err
}

// MarkMangaNotificationsRead is called when the reader opens a title/chapter.
func (a *App) MarkMangaNotificationsRead(userID, mangaID int64) {
	_, _ = a.DB.Exec(`UPDATE notifications SET state='read' WHERE user_id=? AND manga_id=? AND state='new'`, userID, mangaID)
}

// LibrarySettings are per-title switches of a library entry.
type LibrarySettings struct {
	Notify       bool   `json:"notify"`
	AutoDownload bool   `json:"autoDownload"`
	Status       string `json:"status"` // auto | plan | reading | completed | paused | dropped
}

func (a *App) GetLibrarySettings(userID, mangaID int64) (LibrarySettings, bool) {
	var n, d int
	var st string
	if err := a.DB.QueryRow(`SELECT notify,auto_dl,status FROM library WHERE user_id=? AND manga_id=?`, userID, mangaID).Scan(&n, &d, &st); err != nil {
		return LibrarySettings{}, false
	}
	return LibrarySettings{Notify: n == 1, AutoDownload: d == 1, Status: st}, true
}

func (a *App) SetLibrarySettings(userID, mangaID int64, s LibrarySettings) error {
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	if s.Status != "" && !validShelf(s.Status) {
		return fmt.Errorf("estado de lectura no válido")
	}
	res, err := a.DB.Exec(`UPDATE library SET notify=?, auto_dl=?, status=COALESCE(NULLIF(?,''),status) WHERE user_id=? AND manga_id=?`, b(s.Notify), b(s.AutoDownload), s.Status, userID, mangaID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type UpdateStatus struct {
	Running      bool  `json:"running"`
	LastCheck    int64 `json:"lastCheck"`
	EveryMinutes int   `json:"everyMinutes"`
	EveryHour    int   `json:"everyHours"`
}

func (a *App) UpdateStatus() UpdateStatus {
	return UpdateStatus{Running: a.updRunning.Load(), LastCheck: a.lastUpdate.Load(), EveryHour: int(a.Cfg.UpdateEvery / time.Hour), EveryMinutes: int(a.Cfg.UpdateEvery / time.Minute)}
}

func (a *App) pruneNotifications() {
	now := time.Now()
	_, _ = a.DB.Exec(`DELETE FROM notifications WHERE state='archived' AND updated_at<?`, now.AddDate(0, 0, -90).Unix())
	_, _ = a.DB.Exec(`DELETE FROM notifications WHERE state='read' AND updated_at<?`, now.AddDate(0, 0, -60).Unix())
}
