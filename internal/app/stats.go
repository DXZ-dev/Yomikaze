package app

import (
	"encoding/json"
	"sort"
	"time"
)

type DayCount struct {
	Day string `json:"day"`
	N   int    `json:"n"`
}

type NameCount struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

type Stats struct {
	ChaptersRead int         `json:"chaptersRead"`
	SeriesRead   int         `json:"seriesRead"`
	Library      int         `json:"library"`
	Week         int         `json:"week"`
	Month        int         `json:"month"`
	Streak       int         `json:"streak"`
	BestStreak   int         `json:"bestStreak"`
	PerDay       []DayCount  `json:"perDay"` // last 30 days
	Genres       []NameCount `json:"genres"`
	Sources      []NameCount `json:"sources"`
}

// ReadingStats summarises a user's activity from the progress table.
func (a *App) ReadingStats(userID int64, allowAdult bool) (*Stats, error) {
	ad := boolInt(allowAdult)
	st := &Stats{PerDay: []DayCount{}, Genres: []NameCount{}, Sources: []NameCount{}}
	_ = a.DB.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT c.manga_id) FROM progress p JOIN chapters c ON c.id=p.chapter_id
JOIN manga m ON m.id=c.manga_id WHERE p.user_id=? AND p.read=1 AND (m.adult=0 OR ?=1)`, userID, ad).Scan(&st.ChaptersRead, &st.SeriesRead)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM library l JOIN manga m ON m.id=l.manga_id WHERE l.user_id=? AND (m.adult=0 OR ?=1)`, userID, ad).Scan(&st.Library)
	now := time.Now()
	days := map[string]int{}
	rows, err := a.DB.Query(`SELECT date(p.updated_at,'unixepoch','localtime'), COUNT(*) FROM progress p JOIN chapters c ON c.id=p.chapter_id
JOIN manga m ON m.id=c.manga_id WHERE p.user_id=? AND p.read=1 AND (m.adult=0 OR ?=1) GROUP BY 1`, userID, ad)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d string
		var n int
		if rows.Scan(&d, &n) == nil {
			days[d] = n
		}
	}
	rows.Close()
	for i := 29; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		st.PerDay = append(st.PerDay, DayCount{d, days[d]})
		if i < 7 {
			st.Week += days[d]
		}
		st.Month += days[d]
	}
	// streaks over all history
	run, best := 0, 0
	var prevDay time.Time
	cur := 0
	for i := 0; ; i++ {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		if days[d] > 0 {
			cur++
			continue
		}
		if i == 0 { // today may still be empty
			continue
		}
		break
	}
	st.Streak = cur
	for _, d := range sortedDays(days) {
		t, _ := time.ParseInLocation("2006-01-02", d, time.Local)
		if run > 0 && t.Sub(prevDay).Hours() < 36 {
			run++
		} else {
			run = 1
		}
		prevDay = t
		if run > best {
			best = run
		}
	}
	st.BestStreak = best
	grows, err := a.DB.Query(`SELECT m.genres FROM progress p JOIN chapters c ON c.id=p.chapter_id JOIN manga m ON m.id=c.manga_id
WHERE p.user_id=? AND p.read=1 AND (m.adult=0 OR ?=1)`, userID, ad)
	if err == nil {
		cnt := map[string]int{}
		for grows.Next() {
			var raw string
			if grows.Scan(&raw) == nil {
				for _, g := range parseStrings(raw) {
					cnt[g]++
				}
			}
		}
		grows.Close()
		st.Genres = topN(cnt, 8)
	}
	srows, err := a.DB.Query(`SELECT m.source, COUNT(*) FROM progress p JOIN chapters c ON c.id=p.chapter_id JOIN manga m ON m.id=c.manga_id
WHERE p.user_id=? AND p.read=1 AND (m.adult=0 OR ?=1) GROUP BY 1`, userID, ad)
	if err == nil {
		cnt := map[string]int{}
		for srows.Next() {
			var s string
			var n int
			if srows.Scan(&s, &n) == nil {
				name := s
				if src, ok := a.Sources.Get(s); ok {
					name = src.Info().Name
				}
				cnt[name] += n
			}
		}
		srows.Close()
		st.Sources = topN(cnt, 6)
	}
	return st, nil
}

func sortedDays(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for d, n := range m {
		if n > 0 {
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}

func parseStrings(raw string) []string {
	var v []string
	_ = json.Unmarshal([]byte(raw), &v)
	return v
}

func topN(m map[string]int, n int) []NameCount {
	out := make([]NameCount, 0, len(m))
	for k, v := range m {
		out = append(out, NameCount{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}
