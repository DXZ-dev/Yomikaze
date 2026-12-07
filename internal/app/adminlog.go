package app

import (
	"context"
	"time"
)

// AdminLogEntry is one action taken from the administration panel.
type AdminLogEntry struct {
	At     int64  `json:"at"`
	Admin  string `json:"admin"`
	Action string `json:"action"`
	Target string `json:"target"`
}

// LogAdmin records an admin action (best effort: never blocks the action itself).
func (a *App) LogAdmin(admin, action, target string) {
	_, _ = a.DB.Exec(`INSERT INTO admin_log(at,admin,action,target) VALUES(?,?,?,?)`, time.Now().Unix(), admin, action, target)
	_, _ = a.DB.Exec(`DELETE FROM admin_log WHERE id NOT IN (SELECT id FROM admin_log ORDER BY id DESC LIMIT 500)`)
}

func (a *App) AdminLog(limit int) []AdminLogEntry {
	out := []AdminLogEntry{}
	rows, err := a.DB.Query(`SELECT at,admin,action,target FROM admin_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var e AdminLogEntry
		if rows.Scan(&e.At, &e.Admin, &e.Action, &e.Target) == nil {
			out = append(out, e)
		}
	}
	return out
}

// UsernameByID returns the username for logs ("#id" when unknown).
func (a *App) UsernameByID(id int64) string {
	var n string
	if a.DB.QueryRow(`SELECT username FROM users WHERE id=?`, id).Scan(&n) != nil {
		return "#" + itoa(id)
	}
	return n
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// RevokeSessions signs a user out everywhere.
func (a *App) RevokeSessions(uid int64) (int64, error) {
	res, err := a.DB.Exec(`DELETE FROM sessions WHERE user_id=?`, uid)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

type AdminStats struct {
	Users         map[string]int `json:"users"` // por rol
	Verified      int            `json:"verified"`
	Unverified    int            `json:"unverified"`
	NoEmail       int            `json:"noEmail"`
	NewUsers7d    int            `json:"newUsers7d"`
	Sessions      int            `json:"sessions"`
	Titles        int            `json:"titles"`
	TitlesAdult   int            `json:"titlesAdult"`
	Chapters      int            `json:"chapters"`
	LibraryItems  int            `json:"libraryItems"`
	ReadChapters  int            `json:"readChapters"`
	Active7d      int            `json:"active7d"`
	TopSources    []AdminCount   `json:"topSources"`
	SignupsPerDay []AdminCount   `json:"signupsPerDay"`
	TopSeries     []AdminCount   `json:"topSeries"`    // series más leídas en 30 días
	ReadsPerDay   []AdminCount   `json:"readsPerDay"`  // capítulos leídos por día (14 días)
	SourceHealth  []SourceStat   `json:"sourceHealth"` // fuentes en uso con su estado y latencia
	Crashes       int            `json:"crashes"`
}

type SourceStat struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Ms     int64  `json:"ms"`
	Fails  int    `json:"fails"`
	Titles int    `json:"titles"`
}

type AdminCount struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

func (a *App) AdminStats() AdminStats {
	st := AdminStats{Users: map[string]int{}, TopSources: []AdminCount{}, SignupsPerDay: []AdminCount{}, TopSeries: []AdminCount{}, ReadsPerDay: []AdminCount{}, SourceHealth: []SourceStat{}}
	defer a.fillUsageStats(&st)
	one := func(dst *int, q string, args ...any) { _ = a.DB.QueryRow(q, args...).Scan(dst) }
	if rows, err := a.DB.Query(`SELECT role,COUNT(*) FROM users GROUP BY role`); err == nil {
		for rows.Next() {
			var r string
			var n int
			if rows.Scan(&r, &n) == nil {
				st.Users[r] = n
			}
		}
		rows.Close()
	}
	now := time.Now().Unix()
	one(&st.Verified, `SELECT COUNT(*) FROM users WHERE email_verified=1`)
	one(&st.Unverified, `SELECT COUNT(*) FROM users WHERE email IS NOT NULL AND email<>'' AND email_verified=0 AND role<>'pending'`)
	one(&st.NoEmail, `SELECT COUNT(*) FROM users WHERE (email IS NULL OR email='') AND role<>'pending'`)
	one(&st.NewUsers7d, `SELECT COUNT(*) FROM users WHERE created_at>?`, now-7*86400)
	one(&st.Sessions, `SELECT COUNT(DISTINCT user_id) FROM sessions WHERE expires_at>?`, now)
	one(&st.Titles, `SELECT COUNT(*) FROM manga`)
	one(&st.TitlesAdult, `SELECT COUNT(*) FROM manga WHERE adult=1`)
	one(&st.Chapters, `SELECT COUNT(*) FROM chapters`)
	one(&st.LibraryItems, `SELECT COUNT(*) FROM library`)
	one(&st.ReadChapters, `SELECT COUNT(*) FROM progress WHERE read=1`)
	one(&st.Active7d, `SELECT COUNT(DISTINCT user_id) FROM progress WHERE updated_at>?`, now-7*86400)
	if rows, err := a.DB.Query(`SELECT source,COUNT(*) c FROM manga GROUP BY source ORDER BY c DESC LIMIT 8`); err == nil {
		for rows.Next() {
			var nc AdminCount
			if rows.Scan(&nc.Name, &nc.N) == nil {
				if src, ok := a.Sources.Get(nc.Name); ok {
					nc.Name = src.Info().Name
				}
				st.TopSources = append(st.TopSources, nc)
			}
		}
		rows.Close()
	}
	if rows, err := a.DB.Query(`SELECT date(created_at,'unixepoch') d,COUNT(*) FROM users WHERE created_at>? GROUP BY d ORDER BY d`, now-30*86400); err == nil {
		for rows.Next() {
			var nc AdminCount
			if rows.Scan(&nc.Name, &nc.N) == nil {
				st.SignupsPerDay = append(st.SignupsPerDay, nc)
			}
		}
		rows.Close()
	}
	return st
}

// RetrySource probes a source right now (used by the "reconectar" button).
func (a *App) RetrySource(id string) (SourceHealth, bool) {
	src, ok := a.Sources.Get(id)
	if !ok {
		return SourceHealth{}, false
	}
	a.probeOne(context.Background(), src, id)
	return a.Health(id), true
}
