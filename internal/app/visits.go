package app

import (
	"errors"
	"time"
)

// Visit is the day-streak of a user: consecutive days on which they opened Yomikaze.
type Visit struct {
	Streak int    `json:"streak"`
	Best   int    `json:"best"`
	Last   string `json:"last"`
	New    bool   `json:"new"` // true when this call counted a new day
}

const dayFmt = "2006-01-02"

// TouchVisit registers that the user opened the app on the given local day (YYYY-MM-DD).
// The same day twice changes nothing; yesterday continues the streak; anything older restarts it at 1.
func (a *App) TouchVisit(uid int64, day string) (Visit, error) {
	d, err := time.Parse(dayFmt, day)
	if err != nil {
		return Visit{}, errors.New("fecha no válida")
	}
	// la fecha la manda el navegador (su zona horaria); se acepta solo cerca de la hora del servidor
	if diff := time.Since(d); diff < -36*time.Hour || diff > 84*time.Hour {
		return Visit{}, errors.New("fecha fuera de rango")
	}
	var v Visit
	if err := a.DB.QueryRow(`SELECT visit_streak,visit_best,visit_last FROM users WHERE id=?`, uid).Scan(&v.Streak, &v.Best, &v.Last); err != nil {
		return Visit{}, ErrNotFound
	}
	if v.Last == day {
		return v, nil
	}
	if last, err := time.Parse(dayFmt, v.Last); err == nil && d.Sub(last) == 24*time.Hour {
		v.Streak++
	} else if err == nil && d.Before(last) {
		return v, nil // el reloj del navegador va por detrás: no se pisa un día posterior
	} else {
		v.Streak = 1
	}
	if v.Streak > v.Best {
		v.Best = v.Streak
	}
	v.Last, v.New = day, true
	_, err = a.DB.Exec(`UPDATE users SET visit_streak=?,visit_best=?,visit_last=? WHERE id=?`, v.Streak, v.Best, v.Last, uid)
	return v, err
}
