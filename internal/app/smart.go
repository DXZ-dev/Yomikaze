package app

// smartDownloads runs after a chapter is finished. Prefs: smartAhead = how many
// following chapters to keep downloaded (0 = off); smartClean = delete finished
// chapters' downloads, keeping the most recent one.
func (a *App) smartDownloads(userID, chapterID int64) {
	if !a.IsAdmin(userID) {
		return
	}
	p := a.GetPrefs(userID)
	ahead := 0
	if f, ok := p["smartAhead"].(float64); ok && f > 0 && f <= 20 {
		ahead = int(f)
	}
	clean, _ := p["smartClean"].(bool)
	if ahead == 0 && !clean {
		return
	}
	var mangaID int64
	var num float64
	var lang string
	if a.DB.QueryRow(`SELECT manga_id, number, lang FROM chapters WHERE id=?`, chapterID).Scan(&mangaID, &num, &lang) != nil {
		return
	}
	if ahead > 0 {
		rows, err := a.DB.Query(`SELECT c.id FROM chapters c LEFT JOIN progress p ON p.chapter_id=c.id AND p.user_id=?
WHERE c.manga_id=? AND c.lang=? AND c.number>? AND COALESCE(p.read,0)=0 ORDER BY c.number ASC LIMIT ?`, userID, mangaID, lang, num, ahead)
		if err == nil {
			var ids []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
			if len(ids) > 0 {
				_, _ = a.EnqueueDownload(ids)
			}
		}
	}
	if clean {
		rows, err := a.DB.Query(`SELECT c.id FROM chapters c JOIN progress p ON p.chapter_id=c.id AND p.user_id=? AND p.read=1
JOIN downloads d ON d.chapter_id=c.id AND d.status='done'
WHERE c.manga_id=? AND c.lang=? AND c.number<? ORDER BY c.number DESC LIMIT 200 OFFSET 1`, userID, mangaID, lang, num)
		if err == nil {
			var ids []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
			for _, id := range ids {
				_ = a.DeleteDownload(id)
			}
		}
	}
}

// IsAdmin reports whether the user is an administrator. Only administrators may
// store chapters on the server; everyone else downloads to their own device.
func (a *App) IsAdmin(userID int64) bool {
	var role string
	return a.DB.QueryRow(`SELECT role FROM users WHERE id=?`, userID).Scan(&role) == nil && role == "admin"
}

// ServerCopy is another entry of the same series that has chapters stored on the server.
type ServerCopy struct {
	MangaID    int64  `json:"mangaId"`
	Title      string `json:"title"`
	SourceName string `json:"sourceName"`
	Chapters   int    `json:"chapters"`
}

// ServerCopies finds related entries (other sources) whose chapters are already
// downloaded on the server, so readers can use them instead of a live source.
func (a *App) ServerCopies(mangaID int64, allowAdult bool) []ServerCopy {
	rows, err := a.DB.Query(`SELECT m.id, m.title, m.source, COUNT(d.chapter_id) FROM (
  SELECT alt_id AS oid FROM manga_alts WHERE manga_id=?1 UNION SELECT manga_id FROM manga_alts WHERE alt_id=?1) x
JOIN manga m ON m.id=x.oid JOIN chapters c ON c.manga_id=m.id JOIN downloads d ON d.chapter_id=c.id AND d.status='done'
WHERE (m.adult=0 OR ?2=1) GROUP BY m.id HAVING COUNT(d.chapter_id)>0 ORDER BY 4 DESC LIMIT 5`, mangaID, boolInt(allowAdult))
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []ServerCopy{}
	for rows.Next() {
		var c ServerCopy
		var src string
		if rows.Scan(&c.MangaID, &c.Title, &src, &c.Chapters) == nil {
			c.SourceName = src
			if s, ok := a.Sources.Get(src); ok {
				c.SourceName = s.Info().Name
			}
			out = append(out, c)
		}
	}
	return out
}
