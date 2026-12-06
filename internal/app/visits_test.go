package app

import (
	"testing"
	"time"
)

func TestVisitStreak(t *testing.T) {
	a, uid := newTestApp(t)
	day := func(off int) string { return time.Now().UTC().AddDate(0, 0, off).Format(dayFmt) }
	v, err := a.TouchVisit(uid, day(-2))
	if err != nil || v.Streak != 1 || !v.New {
		t.Fatalf("primer día: %+v %v", v, err)
	}
	if v, _ = a.TouchVisit(uid, day(-2)); v.Streak != 1 || v.New {
		t.Fatalf("mismo día no cuenta: %+v", v)
	}
	if v, _ = a.TouchVisit(uid, day(-1)); v.Streak != 2 || !v.New {
		t.Fatalf("día siguiente suma: %+v", v)
	}
	if v, _ = a.TouchVisit(uid, day(0)); v.Streak != 3 || v.Best != 3 {
		t.Fatalf("tercer día: %+v", v)
	}
	if v, _ = a.TouchVisit(uid, day(-1)); v.Streak != 3 {
		t.Fatalf("un día anterior no resta: %+v", v)
	}
	if _, err := a.TouchVisit(uid, "no-es-fecha"); err == nil {
		t.Fatal("debe rechazar fechas inválidas")
	}
	if _, err := a.TouchVisit(uid, day(-40)); err == nil {
		t.Fatal("debe rechazar fechas lejanas")
	}
}
