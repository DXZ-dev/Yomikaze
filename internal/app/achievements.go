package app

import (
	"strconv"
	"strings"
)

// Logros: se calculan a partir de lo que el usuario ya ha hecho (capítulos, series, racha, nivel, biblioteca).
type Achievement struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Icon  string `json:"icon"`
	Goal  int    `json:"goal"`
	Have  int    `json:"have"`
	Done  bool   `json:"done"`
	Group string `json:"group"`
}

type tier struct {
	goal       int
	name, icon string
}

func ach(list *[]Achievement, group, id, desc string, have int, tiers []tier) {
	for _, t := range tiers {
		*list = append(*list, Achievement{ID: id + strconv.Itoa(t.goal), Name: t.name, Desc: strings.ReplaceAll(desc, "#", strconv.Itoa(t.goal)), Icon: t.icon, Goal: t.goal, Have: min(have, t.goal), Done: have >= t.goal, Group: group})
	}
}

// Achievements devuelve todos los logros con su progreso.
func (a *App) Achievements(uid int64, x XP) []Achievement {
	var best, lib int
	_ = a.DB.QueryRow(`SELECT visit_best FROM users WHERE id=?`, uid).Scan(&best)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM library WHERE user_id=?`, uid).Scan(&lib)
	var l []Achievement
	ach(&l, "Lectura", "chap", "Lee # capítulos", x.Chapters, []tier{{1, "Primera página", "📖"}, {25, "Ratón de biblioteca", "🐭"}, {100, "Lector constante", "📚"}, {500, "Devorador de capítulos", "🔥"}, {2000, "Biblioteca andante", "🏛️"}, {10000, "Leyenda del papel", "🐉"}})
	ach(&l, "Series", "series", "Termina # series completas", x.Series, []tier{{1, "Final feliz", "🏁"}, {5, "Cerrando historias", "🔖"}, {20, "Coleccionista de finales", "🎖️"}, {100, "Maratón eterna", "🏆"}})
	ach(&l, "Constancia", "streak", "Entra # días seguidos", best, []tier{{3, "Calentando", "🕯️"}, {7, "Una semana", "📅"}, {30, "Un mes sin faltar", "🌙"}, {100, "Hábito de hierro", "⚙️"}, {365, "Un año contigo", "🎆"}})
	ach(&l, "Nivel", "level", "Llega al nivel #", x.Level, []tier{{5, "Aprendiz", "🌱"}, {20, "Otaku", "⚡"}, {50, "Maestro", "🏯"}, {100, "Leyenda", "🐲"}, {500, "Semidiós", "🔱"}, {1000, "Dios del manga", "👑"}})
	ach(&l, "Biblioteca", "lib", "Guarda # series en tu biblioteca", lib, []tier{{1, "Primer favorito", "⭐"}, {10, "Estantería llena", "🗂️"}, {50, "Archivista", "🏰"}, {200, "Gran colección", "💎"}})
	return l
}
