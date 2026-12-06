package app

// Reading shelves. "auto" is not a shelf: it means "derive it from progress".
var shelves = map[string]bool{"auto": true, "plan": true, "reading": true, "completed": true, "paused": true, "dropped": true}

func validShelf(s string) bool { return shelves[s] }

// Resume tells where a reader should continue a series.
type Resume struct {
	ChapterID int64   `json:"chapterId"`
	Number    float64 `json:"number"`
	Title     string  `json:"title"`
	Page      int     `json:"page"`
	Started   bool    `json:"started"` // false: nothing read yet, this is the first chapter
}

// fillContinuity adds shelf, progress counters and the "continue here" chapter
// to a user's library listing.
func (a *App) fillContinuity(userID int64, zone string, items []*Manga, langs []string) {
	if len(items) == 0 {
		return
	}
	manual := map[int64]string{}
	if rows, err := a.DB.Query(`SELECT manga_id,status FROM library WHERE user_id=? AND zone=?`, userID, zone); err == nil {
		for rows.Next() {
			var id int64
			var st string
			if rows.Scan(&id, &st) == nil {
				manual[id] = st
			}
		}
		rows.Close()
	}
	lc, largs := langClause("c.lang", langs)
	rows, err := a.DB.Query(`SELECT c.manga_id,c.id,c.number,c.title,COALESCE(p.page,0),COALESCE(p.read,0),COALESCE(p.updated_at,0)
FROM chapters c LEFT JOIN progress p ON p.chapter_id=c.id AND p.user_id=?
WHERE c.manga_id IN (SELECT manga_id FROM library WHERE user_id=? AND zone=?) AND `+lc+` AND `+visibleChapterSQL+` ORDER BY c.manga_id, c.number ASC, c.id ASC`,
		append([]any{userID, userID, zone}, largs...)...)
	type chap struct {
		id      int64
		num     float64
		title   string
		page    int
		read    bool
		updated int64
	}
	byManga := map[int64][]chap{}
	if err == nil {
		for rows.Next() {
			var mid int64
			var c chap
			var rd int
			if rows.Scan(&mid, &c.id, &c.num, &c.title, &c.page, &rd, &c.updated) == nil {
				c.read = rd == 1
				byManga[mid] = append(byManga[mid], c)
			}
		}
		rows.Close()
	}
	for _, m := range items {
		chs := byManga[m.ID]
		m.Total = len(chs)
		var last int64
		var lastReadIdx = -1
		touched := false
		inProg := -1
		for i, c := range chs {
			if c.read {
				m.ReadCount++
			}
			if c.read || c.page > 0 {
				touched = true
			}
			if c.updated > last {
				last = c.updated
			}
			if c.read && (lastReadIdx < 0 || c.updated >= chs[lastReadIdx].updated) {
				lastReadIdx = i
			}
			if !c.read && c.page > 0 && (inProg < 0 || c.updated > chs[inProg].updated) {
				inProg = i
			}
		}
		m.LastReadAt = last
		pick := func(i int, started bool) {
			c := chs[i]
			m.Resume = &Resume{ChapterID: c.id, Number: c.num, Title: c.title, Page: c.page, Started: started}
		}
		switch {
		case inProg >= 0:
			pick(inProg, true)
		case lastReadIdx >= 0:
			for i := lastReadIdx + 1; i < len(chs); i++ { // next unread after the last one read
				if !chs[i].read {
					pick(i, true)
					break
				}
			}
			if m.Resume == nil {
				for i := range chs { // skipped an earlier one
					if !chs[i].read {
						pick(i, true)
						break
					}
				}
			}
		case len(chs) > 0:
			pick(0, false)
		}
		if st := manual[m.ID]; st != "" && st != "auto" {
			m.Shelf = st
		} else {
			m.ShelfAuto = true
			switch {
			case m.Total > 0 && m.ReadCount >= m.Total:
				m.Shelf = "completed"
			case touched:
				m.Shelf = "reading"
			default:
				m.Shelf = "plan"
			}
		}
	}
}
