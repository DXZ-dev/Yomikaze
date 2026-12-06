package app

import (
	"context"
	"os"
	"testing"
	"time"

	"mangaku/internal/source"
)

func seededLibrary(t *testing.T) (*App, int64, int64, map[float64]int64) {
	fs := &fakeSource{id: "s", titles: map[string]string{"a": "Series A"}, chaps: map[string][]source.Chapter{"a": chapters(5)}}
	a, uid := newTestApp(t, fs)
	ms, _ := a.StoreListing(uid, "s", fs.listing().Items, []string{"en"})
	id := ms[0].ID
	_, _ = a.AddToLibrary(uid, id)
	_, _ = a.SyncChapters(context.Background(), id, []string{"en"}, true)
	chs, _ := a.ListChapters(uid, id, []string{"en"})
	by := map[float64]int64{}
	for _, c := range chs {
		by[c.Number] = c.ID
	}
	return a, uid, id, by
}

func TestCollections(t *testing.T) {
	a, uid, mid, _ := seededLibrary(t)
	cid, err := a.CreateCollection(uid, "  Favoritos ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateCollection(uid, "favoritos"); err == nil {
		t.Fatal("duplicate name (case-insensitive) should fail")
	}
	if _, err := a.CreateCollection(uid, "   "); err == nil {
		t.Fatal("empty name should fail")
	}
	if err := a.SetCollectionItem(uid, cid, mid, true); err != nil {
		t.Fatal(err)
	}
	if err := a.SetCollectionItem(uid+99, cid, mid, true); err == nil {
		t.Fatal("another user must not edit it")
	}
	l, _ := a.Collections(uid)
	if len(l) != 1 || l[0].Name != "Favoritos" || l[0].Count != 1 || l[0].MangaIDs[0] != mid {
		t.Fatalf("collections: %+v", l)
	}
	_ = a.SetCollectionItem(uid, cid, mid, false)
	if l, _ = a.Collections(uid); l[0].Count != 0 {
		t.Fatalf("after remove: %+v", l)
	}
	_ = a.DeleteCollection(uid, cid)
	if l, _ = a.Collections(uid); len(l) != 0 {
		t.Fatal("not deleted")
	}
}

func TestReadingStats(t *testing.T) {
	a, uid, _, by := seededLibrary(t)
	for n := 1.0; n <= 3; n++ {
		_ = a.SetProgress(uid, by[n], 1, true)
	}
	st, err := a.ReadingStats(uid, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.ChaptersRead != 3 || st.SeriesRead != 1 || st.Library != 1 || st.Week != 3 || st.Streak != 1 || st.BestStreak != 1 || len(st.PerDay) != 30 {
		t.Fatalf("stats: %+v", st)
	}
	if st.PerDay[29].N != 3 {
		t.Fatalf("today: %+v", st.PerDay[29])
	}
	if len(st.Sources) != 1 {
		t.Fatalf("sources: %+v", st.Sources)
	}
}

func TestBackupRotation(t *testing.T) {
	a, _ := newTestApp(t)
	for i := 0; i < keepBackups+3; i++ {
		if _, err := a.BackupNow(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(1100 * time.Millisecond)
	}
	l := a.ListBackups()
	if len(l) != keepBackups {
		t.Fatalf("kept %d backups", len(l))
	}
	if st, err := os.Stat(a.BackupDir() + "/" + l[0].Name); err != nil || st.Size() == 0 {
		t.Fatal("backup file empty")
	}
}

func TestSmartDownloads(t *testing.T) {
	a, uid, _, by := seededLibrary(t)
	_ = a.SetPrefs(uid, Prefs{"smartAhead": float64(2)})
	a.smartDownloads(uid, by[1])
	var n int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM downloads WHERE chapter_id IN (?,?)`, by[2], by[3]).Scan(&n)
	if n != 2 {
		t.Fatalf("queued ahead: %d", n)
	}
	var other int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM downloads WHERE chapter_id IN (?,?)`, by[4], by[5]).Scan(&other)
	if other != 0 {
		t.Fatalf("queued too many: %d", other)
	}
}

func TestServerCopiesAndAdmin(t *testing.T) {
	a, uid, mid, by := seededLibrary(t)
	if !a.IsAdmin(uid) {
		t.Fatal("first user should be admin")
	}
	other, _ := a.CreateUser("lector", "password123", "user")
	if a.IsAdmin(other.ID) {
		t.Fatal("normal user is not admin")
	}
	// a second entry of the same series with a downloaded chapter
	res, err := a.DB.Exec(`INSERT INTO manga(source,ref,title) VALUES('s','b','Series A (b)')`)
	if err != nil {
		t.Fatal(err)
	}
	alt, _ := res.LastInsertId()
	r2, _ := a.DB.Exec(`INSERT INTO chapters(manga_id,ref,number,lang) VALUES(?, 'x', 1, 'en')`, alt)
	cid, _ := r2.LastInsertId()
	_, _ = a.DB.Exec(`INSERT INTO manga_alts(manga_id,alt_id,score) VALUES(?,?,0.9)`, mid, alt)
	_, _ = a.DB.Exec(`INSERT INTO downloads(chapter_id,status,pages,total,error,updated_at) VALUES(?,'done',1,1,'',0)`, cid)
	if c := a.ServerCopies(mid, false); len(c) != 1 || c[0].MangaID != alt || c[0].Chapters != 1 {
		t.Fatalf("copies: %+v", c)
	}
	if c := a.ServerCopies(alt, false); len(c) != 0 {
		t.Fatalf("reverse link should find none (own chapters excluded): %+v", c)
	}
	// smart downloads never queue for non-admins
	_ = a.SetPrefs(other.ID, Prefs{"smartAhead": float64(3)})
	_, _ = a.AddToLibrary(other.ID, mid)
	a.smartDownloads(other.ID, by[1])
	var n int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM downloads WHERE chapter_id=?`, by[2]).Scan(&n)
	if n != 0 {
		t.Fatal("non-admin queued a server download")
	}
}

func TestBadgesAndLevel(t *testing.T) {
	b := badges(&Stats{ChaptersRead: 60, SeriesRead: 4, BestStreak: 3, Library: 2})
	done := map[string]bool{}
	for _, x := range b {
		done[x.ID] = x.Done
	}
	if !done["first"] || !done["ch50"] || !done["s3"] || !done["st3"] || done["st7"] || done["lib10"] {
		t.Fatalf("logros inesperados: %v", done)
	}
}
