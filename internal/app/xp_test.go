package app

import "testing"

func TestLevelCurve(t *testing.T) {
	cases := []struct{ total, lvl, in, need int }{{0, 1, 0, 80}, {79, 1, 79, 80}, {80, 2, 0, 80}, {160, 3, 0, 81}, {760, 10, 22, 85}}
	for _, c := range cases {
		if l, in, n := levelFor(c.total); l != c.lvl || in != c.in || n != c.need {
			t.Errorf("total=%d: got %d/%d/%d want %d/%d/%d", c.total, l, in, n, c.lvl, c.in, c.need)
		}
	}
	x := BuildXP(30, 2) // 300 + 200 = 500 XP
	if x.Total != 500 || x.Level != 7 || x.Title != "Aprendiz" || x.NextTitle != "Lector" || x.NextTitleAt != 10 || x.Max {
		t.Fatalf("%+v", x)
	}
}

func TestThousandLevels(t *testing.T) {
	total := 0
	for l := 1; l < MaxLevel; l++ {
		total += needFor(l)
	}
	t.Logf("XP total para el nivel %d: %d (%d capítulos)", MaxLevel, total, total/XPPerChapter)
	if total < 200000 || total > 600000 {
		t.Fatalf("la curva debe ser un objetivo largo pero alcanzable, dio %d", total)
	}
	if l, _, _ := levelFor(total - 1); l != MaxLevel-1 {
		t.Fatalf("un XP antes del máximo: nivel %d", l)
	}
	x := BuildXP(total/XPPerChapter+1000, 0)
	if x.Level != MaxLevel || !x.Max || x.Pct != 100 || x.Title != "Dios del manga" || x.NextTitle != "" {
		t.Fatalf("%+v", x)
	}
	prev := 0
	for _, r := range ranks {
		if r.From <= prev || r.From > MaxLevel {
			t.Fatalf("rangos desordenados en %d", r.From)
		}
		prev = r.From
	}
}

func TestSeriesCompletionXP(t *testing.T) {
	a, uid := newTestApp(t)
	exec := func(q string, args ...any) {
		if _, err := a.DB.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO manga(id,source,ref,title) VALUES(1,'x','a','A'),(2,'x','b','B')`)
	for i := 1; i <= 4; i++ { // serie A: 4 capítulos
		exec(`INSERT INTO chapters(id,manga_id,ref,number) VALUES(?,1,?,?)`, i, "a"+string(rune('0'+i)), i)
	}
	for i := 5; i <= 7; i++ { // serie B: 3 capítulos
		exec(`INSERT INTO chapters(id,manga_id,ref,number) VALUES(?,2,?,?)`, i, "b"+string(rune('0'+i)), i-4)
	}
	read := func(ch int) {
		exec(`INSERT OR REPLACE INTO progress(user_id,chapter_id,page,read,updated_at) VALUES(?,?,0,1,1)`, uid, ch)
	}
	for ch := 1; ch <= 3; ch++ {
		read(ch)
	}
	if x := a.UserXP(uid); x.Chapters != 3 || x.Series != 0 || x.Total != 30 {
		t.Fatalf("serie A incompleta: %+v", x)
	}
	read(4)
	for ch := 5; ch <= 7; ch++ {
		read(ch)
	}
	if x := a.UserXP(uid); x.Chapters != 7 || x.Series != 2 || x.Total != 70+200 {
		t.Fatalf("dos series completas: %+v", x)
	}
}
