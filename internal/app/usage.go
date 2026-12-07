package app

import (
	"os"
	"path/filepath"
	"sort"
	"time"
)

// fillUsageStats añade a las cifras del panel lo que se lee, cuándo y cómo van las fuentes.
func (a *App) fillUsageStats(st *AdminStats) {
	now := time.Now().Unix()
	if rows, err := a.DB.Query(`SELECT m.title, COUNT(*) c FROM progress p JOIN chapters c ON c.id=p.chapter_id JOIN manga m ON m.id=c.manga_id
WHERE p.read=1 AND p.updated_at>? GROUP BY m.id ORDER BY c DESC, m.title LIMIT 10`, now-30*86400); err == nil {
		for rows.Next() {
			var nc AdminCount
			if rows.Scan(&nc.Name, &nc.N) == nil {
				st.TopSeries = append(st.TopSeries, nc)
			}
		}
		rows.Close()
	}
	if rows, err := a.DB.Query(`SELECT date(updated_at,'unixepoch') d, COUNT(*) FROM progress WHERE read=1 AND updated_at>? GROUP BY d ORDER BY d`, now-14*86400); err == nil {
		for rows.Next() {
			var nc AdminCount
			if rows.Scan(&nc.Name, &nc.N) == nil {
				st.ReadsPerDay = append(st.ReadsPerDay, nc)
			}
		}
		rows.Close()
	}
	titles := map[string]int{}
	if rows, err := a.DB.Query(`SELECT source, COUNT(*) FROM manga GROUP BY source`); err == nil {
		for rows.Next() {
			var id string
			var n int
			if rows.Scan(&id, &n) == nil {
				titles[id] = n
			}
		}
		rows.Close()
	}
	for _, src := range a.Sources.List() {
		i := src.Info()
		h := a.Health(i.ID)
		if titles[i.ID] == 0 && h.Status == "unknown" {
			continue
		}
		st.SourceHealth = append(st.SourceHealth, SourceStat{Name: i.Name, Status: h.Status, Ms: h.Ms, Fails: h.Fails, Titles: titles[i.ID]})
	}
	rank := map[string]int{"down": 0, "slow": 1, "unknown": 2, "ok": 3}
	sort.SliceStable(st.SourceHealth, func(i, j int) bool {
		x, y := st.SourceHealth[i], st.SourceHealth[j]
		if rank[x.Status] != rank[y.Status] {
			return rank[x.Status] < rank[y.Status]
		}
		return x.Ms > y.Ms
	})
	if len(st.SourceHealth) > 25 {
		st.SourceHealth = st.SourceHealth[:25]
	}
	if ents, err := os.ReadDir(filepath.Join(a.Cfg.DataDir, "crashes")); err == nil {
		st.Crashes = len(ents)
	}
}
