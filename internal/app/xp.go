package app

// Sistema de niveles estilo juego: se gana XP leyendo capítulos y terminando series completas.
const (
	XPPerChapter   = 10
	XPPerSeries    = 100
	minSeriesChaps = 3 // una serie cuenta como «completa» desde 3 capítulos (evita regalar XP con one-shots)
	MaxLevel       = 1000
	baseLevelXP    = 80 // XP que pide el nivel 1; cada nivel pide 3 XP más cada 5 niveles
)

// needFor is the XP a level asks to move on to the next one.
func needFor(lvl int) int { return baseLevelXP + (lvl-1)*3/5 }

type rank struct {
	From  int
	Title string
	Icon  string
}

var ranks = []rank{
	{1, "Novato", "🌱"}, {5, "Aprendiz", "📖"}, {10, "Lector", "📚"}, {20, "Otaku", "⚡"}, {35, "Sensei", "🥋"},
	{50, "Maestro", "🏯"}, {75, "Veterano", "🛡️"}, {100, "Leyenda", "🐉"}, {150, "Héroe", "⚔️"}, {200, "Campeón", "🏆"},
	{300, "Gran maestro", "🔮"}, {400, "Mítico", "🌟"}, {500, "Semidiós", "🔱"}, {650, "Inmortal", "🌌"},
	{800, "Ascendido", "🪐"}, {900, "Celestial", "☄️"}, {1000, "Dios del manga", "👑"},
}

// XP is a user's progress in the level system.
type XP struct {
	Level       int    `json:"level"`
	Max         bool   `json:"max"`  // nivel máximo alcanzado
	XP          int    `json:"xp"`   // XP dentro del nivel actual
	Need        int    `json:"need"` // XP que pide este nivel para subir
	Total       int    `json:"total"`
	Pct         int    `json:"pct"`
	Title       string `json:"title"`
	Icon        string `json:"icon"`
	NextTitle   string `json:"nextTitle,omitempty"`
	NextTitleAt int    `json:"nextTitleAt,omitempty"` // nivel en el que llega el siguiente rango
	Chapters    int    `json:"chapters"`
	Series      int    `json:"series"`
	ChapterXP   int    `json:"chapterXp"`
	SeriesXP    int    `json:"seriesXp"`
}

// levelFor converts total XP into level, XP inside the level and the XP the level needs.
// At MaxLevel the bar stays full.
func levelFor(total int) (lvl, in, need int) {
	lvl, in, need = 1, total, needFor(1)
	for lvl < MaxLevel && in >= need {
		in -= need
		lvl++
		need = needFor(lvl)
	}
	if lvl == MaxLevel && in > need {
		in = need
	}
	return
}

// BuildXP computes the whole XP card from the two counters.
func BuildXP(chapters, series int) XP {
	x := XP{Chapters: chapters, Series: series, ChapterXP: chapters * XPPerChapter, SeriesXP: series * XPPerSeries}
	x.Total = x.ChapterXP + x.SeriesXP
	x.Level, x.XP, x.Need = levelFor(x.Total)
	x.Max = x.Level >= MaxLevel
	x.Pct = x.XP * 100 / x.Need
	for i, r := range ranks {
		if x.Level >= r.From {
			x.Title, x.Icon, x.NextTitle, x.NextTitleAt = r.Title, r.Icon, "", 0
			if i+1 < len(ranks) {
				x.NextTitle, x.NextTitleAt = ranks[i+1].Title, ranks[i+1].From
			}
		}
	}
	return x
}

// UserXP counts every chapter read and every fully read series (adult titles included: XP never disappears).
func (a *App) UserXP(uid int64) XP {
	var chapters, series int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM progress WHERE user_id=? AND read=1`, uid).Scan(&chapters)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM (
  SELECT c.manga_id, COUNT(DISTINCT c.number) total, COUNT(DISTINCT CASE WHEN p.read=1 THEN c.number END) done
  FROM chapters c LEFT JOIN progress p ON p.chapter_id=c.id AND p.user_id=?
  WHERE c.manga_id IN (SELECT DISTINCT c2.manga_id FROM progress p2 JOIN chapters c2 ON c2.id=p2.chapter_id WHERE p2.user_id=? AND p2.read=1)
  GROUP BY c.manga_id HAVING total>=? AND done=total)`, uid, uid, minSeriesChaps).Scan(&series)
	return BuildXP(chapters, series)
}
