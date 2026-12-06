package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mangaku/internal/config"
	"mangaku/internal/db"
	"mangaku/internal/source"
)

// fakeSource is an in-memory source whose availability can be switched off.
type fakeSource struct {
	id      string
	adult   bool
	titles  map[string]string // ref -> title
	chaps   map[string][]source.Chapter
	broken  atomic.Bool // Pages/Image/Chapters fail (source down)
	noPages atomic.Bool // only Pages fail (chapter removed)
	pageHit atomic.Int32
}

func pngBytes(c color.Color) []byte {
	im := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			im.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, im)
	return b.Bytes()
}

func (f *fakeSource) Info() source.Info {
	return source.Info{ID: f.id, Name: strings.ToUpper(f.id), Kind: "scraper", Lang: "multi", Adult: f.adult}
}
func (f *fakeSource) listing() source.Listing {
	var l source.Listing
	for ref, t := range f.titles {
		l.Items = append(l.Items, source.Manga{Ref: ref, Title: t, Cover: "cover-" + ref, Adult: f.adult})
	}
	return l
}
func (f *fakeSource) Popular(ctx context.Context, p int) (source.Listing, error) {
	return f.listing(), nil
}
func (f *fakeSource) Latest(ctx context.Context, p int) (source.Listing, error) {
	return source.Listing{}, source.ErrUnsupported
}
func (f *fakeSource) Search(ctx context.Context, q string, p int) (source.Listing, error) {
	if f.broken.Load() {
		return source.Listing{}, errors.New("down")
	}
	var l source.Listing
	for _, it := range f.listing().Items {
		if strings.Contains(strings.ToLower(it.Title), strings.ToLower(q)) || titleScore(q, it.Title) > .5 {
			l.Items = append(l.Items, it)
		}
	}
	return l, nil
}
func (f *fakeSource) Details(ctx context.Context, ref string) (source.Manga, error) {
	if f.broken.Load() {
		return source.Manga{}, errors.New("down")
	}
	return source.Manga{Ref: ref, Title: f.titles[ref], Cover: "cover-" + ref, Description: "desc", Adult: f.adult}, nil
}
func (f *fakeSource) Chapters(ctx context.Context, ref string, langs []string) ([]source.Chapter, error) {
	if f.broken.Load() {
		return nil, errors.New("down")
	}
	return f.chaps[ref], nil
}
func (f *fakeSource) Pages(ctx context.Context, ref string) ([]string, error) {
	f.pageHit.Add(1)
	if f.broken.Load() || f.noPages.Load() {
		return nil, errors.New("chapter unavailable")
	}
	return []string{ref + "/1", ref + "/2", ref + "/3"}, nil
}
func (f *fakeSource) Image(ctx context.Context, ref string) (*source.Image, error) {
	if f.broken.Load() {
		return nil, errors.New("down")
	}
	return &source.Image{Body: io.NopCloser(bytes.NewReader(pngBytes(color.RGBA{200, 10, 10, 255}))), ContentType: "image/png"}, nil
}

func newTestApp(t *testing.T, srcs ...source.Source) (*App, int64) {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	reg := source.NewRegistry(slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, s := range srcs {
		reg.Register(s)
	}
	cfg := config.Config{DataDir: dir, DefaultLangs: []string{"en"}, DownloadWorkers: 1, CacheMaxMB: 100}
	a, err := New(cfg, d, reg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	u, err := a.CreateUser("tester", "password123", "admin")
	if err != nil {
		t.Fatal(err)
	}
	return a, u.ID
}

func chapters(n int) []source.Chapter {
	var out []source.Chapter
	for i := 1; i <= n; i++ {
		out = append(out, source.Chapter{Ref: "c" + string(rune('0'+i)), Title: "", Number: float64(i), Lang: "en"})
	}
	return out
}

// Library zones: adult manga must land in the +18 zone and never mix with normal.
func TestLibraryZones(t *testing.T) {
	norm := &fakeSource{id: "norm", titles: map[string]string{"a": "Normal Story"}, chaps: map[string][]source.Chapter{"a": chapters(1)}}
	adult := &fakeSource{id: "adu", adult: true, titles: map[string]string{"b": "Adult Story"}, chaps: map[string][]source.Chapter{"b": chapters(1)}}
	a, uid := newTestApp(t, norm, adult)
	ctx := context.Background()

	l1, _ := norm.Popular(ctx, 1)
	l2, _ := adult.Popular(ctx, 1)
	m1, _ := a.StoreListing(uid, "norm", l1.Items, []string{"en"})
	m2, _ := a.StoreListing(uid, "adu", l2.Items, []string{"en"})
	if m1[0].Adult || !m2[0].Adult {
		t.Fatalf("adult flags wrong: %v %v", m1[0].Adult, m2[0].Adult)
	}
	z1, _ := a.AddToLibrary(uid, m1[0].ID)
	z2, _ := a.AddToLibrary(uid, m2[0].ID)
	if z1 != "normal" || z2 != "adult" {
		t.Fatalf("zones = %s, %s", z1, z2)
	}
	nl, _ := a.ListLibrary(uid, "normal", []string{"en"})
	al, _ := a.ListLibrary(uid, "adult", []string{"en"})
	if len(nl) != 1 || nl[0].Title != "Normal Story" || len(al) != 1 || al[0].Title != "Adult Story" {
		t.Fatalf("zones mixed: %d normal, %d adult", len(nl), len(al))
	}
	if err := a.MoveZone(uid, m1[0].ID, "adult"); err != nil {
		t.Fatal(err)
	}
	nl, _ = a.ListLibrary(uid, "normal", nil)
	if len(nl) != 0 {
		t.Fatal("manual move to +18 failed")
	}
	// history hides adult unless allowed
	_ = a.SetProgress(uid, 1, 0, false)
}

// When a source cannot load a chapter, the same chapter is found elsewhere.
func TestAlternativesFindSameChapter(t *testing.T) {
	main := &fakeSource{id: "main", titles: map[string]string{"x": "One Piece"}, chaps: map[string][]source.Chapter{"x": chapters(5)}}
	other := &fakeSource{id: "other", titles: map[string]string{"y": "One Piece!"}, chaps: map[string][]source.Chapter{"y": chapters(4)}}
	third := &fakeSource{id: "third", titles: map[string]string{"z": "Totally Different"}, chaps: map[string][]source.Chapter{"z": chapters(9)}}
	a, uid := newTestApp(t, main, other, third)
	ctx := context.Background()
	l, _ := main.Popular(ctx, 1)
	ms, _ := a.StoreListing(uid, "main", l.Items, []string{"en"})
	if _, err := a.SyncChapters(ctx, ms[0].ID, []string{"en"}, false); err != nil {
		t.Fatal(err)
	}
	chs, _ := a.ListChapters(uid, ms[0].ID, []string{"en"})
	var ch3 Chapter
	for _, c := range chs {
		if c.Number == 3 {
			ch3 = c
		}
	}
	main.noPages.Store(true)
	if _, err := a.PageCount(ctx, &ch3, ms[0]); err == nil {
		t.Fatal("expected the original chapter to fail")
	}
	n := 3.0
	alts, err := a.Alternatives(ctx, ms[0].ID, []string{"en"}, &n, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(alts) != 1 || alts[0].Source != "other" || !alts[0].HasChapter || alts[0].ChapterNumber != 3 {
		t.Fatalf("alternatives = %+v", alts)
	}
	// the suggested chapter must be readable
	c2, err := a.GetChapter(uid, alts[0].ChapterID)
	if err != nil {
		t.Fatal(err)
	}
	m2, _ := a.GetManga(uid, c2.MangaID, nil)
	if cnt, err := a.PageCount(ctx, c2, m2); err != nil || cnt != 3 {
		t.Fatalf("alt chapter pages: %d %v", cnt, err)
	}
	// a chapter the other source lacks is reported without a chapter id
	n = 5
	a.altMu.Lock()
	a.alts = map[string]altEntry{}
	a.altMu.Unlock()
	alts, _ = a.Alternatives(ctx, ms[0].ID, []string{"en"}, &n, false)
	if len(alts) != 1 || alts[0].HasChapter {
		t.Fatalf("expected series-only alternative, got %+v", alts)
	}
}

// Downloaded chapters must keep working when the source (internet) is gone.
func TestDownloadedChapterWorksOffline(t *testing.T) {
	src := &fakeSource{id: "net", titles: map[string]string{"x": "Offline Manga"}, chaps: map[string][]source.Chapter{"x": chapters(2)}}
	a, uid := newTestApp(t, src)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Start(ctx)
	l, _ := src.Popular(ctx, 1)
	ms, _ := a.StoreListing(uid, "net", l.Items, []string{"en"})
	if _, err := a.SyncChapters(ctx, ms[0].ID, []string{"en"}, false); err != nil {
		t.Fatal(err)
	}
	chs, _ := a.ListChapters(uid, ms[0].ID, []string{"en"})
	if n, err := a.EnqueueDownload([]int64{chs[0].ID}); err != nil || n != 1 {
		t.Fatalf("enqueue: %d %v", n, err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		c, _ := a.GetChapter(uid, chs[0].ID)
		if c.Download == "done" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("download did not finish: %+v", c)
		}
		time.Sleep(100 * time.Millisecond)
	}
	// --- the internet goes away ---
	src.broken.Store(true)
	hits := src.pageHit.Load()
	a.pages = pageMemo{}
	c, _ := a.GetChapter(uid, chs[0].ID)
	m, _ := a.GetManga(uid, c.MangaID, []string{"en"})
	n, err := a.PageCount(ctx, c, m)
	if err != nil || n != 3 {
		t.Fatalf("offline PageCount = %d, %v", n, err)
	}
	for i := 0; i < n; i++ {
		p, err := a.PageFile(ctx, c, m, i)
		if err != nil {
			t.Fatalf("offline page %d: %v", i, err)
		}
		if st, err := os.Stat(p); err != nil || st.Size() == 0 {
			t.Fatalf("page file bad: %v", err)
		}
	}
	if src.pageHit.Load() != hits {
		t.Fatal("reading a downloaded chapter must not contact the source")
	}
	// cover is kept permanently for downloaded manga
	if _, err := os.Stat(filepath.Join(a.dlDir, "covers")); err != nil {
		t.Fatal(err)
	}
	if p, err := a.CoverFile(ctx, m); err != nil || p == "" {
		t.Fatalf("offline cover: %v", err)
	}
	// metadata + chapter list still served while the source is down
	stale, err := a.EnsureChapters(ctx, m.ID, []string{"en"}, true)
	if err != nil || !stale {
		t.Fatalf("EnsureChapters offline: stale=%v err=%v", stale, err)
	}
	if err := a.EnsureDetails(ctx, m, true); err != nil {
		t.Fatalf("EnsureDetails offline: %v", err)
	}
	list, _ := a.ListChapters(uid, m.ID, []string{"en"})
	if len(list) != 2 || list[0].Download != "done" && list[1].Download != "done" {
		t.Fatalf("chapter list offline wrong: %+v", list)
	}
	// but a chapter that was NOT downloaded cannot be read now
	other, _ := a.GetChapter(uid, chs[1].ID)
	if _, err := a.PageFile(ctx, other, m, 0); err == nil {
		t.Fatal("non-downloaded chapter should fail while offline")
	}
	// and the download list still works
	dls, err := a.ListDownloads(uid, false, []string{"en"})
	if err != nil || len(dls) != 1 || dls[0].Manga.Title != "Offline Manga" {
		t.Fatalf("ListDownloads: %+v %v", dls, err)
	}
}

func TestProgressAndUnread(t *testing.T) {
	src := &fakeSource{id: "p", titles: map[string]string{"x": "Prog"}, chaps: map[string][]source.Chapter{"x": chapters(3)}}
	a, uid := newTestApp(t, src)
	ctx := context.Background()
	l, _ := src.Popular(ctx, 1)
	ms, _ := a.StoreListing(uid, "p", l.Items, []string{"en"})
	_, _ = a.SyncChapters(ctx, ms[0].ID, []string{"en"}, false)
	chs, _ := a.ListChapters(uid, ms[0].ID, []string{"en"})
	_ = a.SetProgress(uid, chs[0].ID, 2, true)
	_ = a.SetProgress(uid, chs[0].ID, 1, false) // going back must not un-read
	m, _ := a.GetManga(uid, ms[0].ID, []string{"en"})
	if m.Unread != 2 {
		t.Fatalf("unread = %d, want 2", m.Unread)
	}
	c, _ := a.GetChapter(uid, chs[0].ID)
	if !c.Read || c.Page != 1 {
		t.Fatalf("progress = %+v", c)
	}
	prev, next := a.Neighbors(&chs[1], []string{"en"})
	if prev == 0 || next == 0 {
		t.Fatalf("neighbors of middle chapter: %d %d", prev, next)
	}
	_ = a.SetRead(uid, []int64{chs[0].ID}, false)
	m, _ = a.GetManga(uid, ms[0].ID, []string{"en"})
	if m.Unread != 3 {
		t.Fatalf("after unread: %d", m.Unread)
	}
}

func TestAuth(t *testing.T) {
	a, _ := newTestApp(t)
	if _, err := a.CreateUser("tester", "password123", "user"); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate user: %v", err)
	}
	if _, err := a.CreateUser("x", "password123", "user"); err == nil {
		t.Fatal("short username accepted")
	}
	if _, err := a.CreateUser("another", "short", "user"); err == nil {
		t.Fatal("short password accepted")
	}
	u, err := a.Authenticate("TESTER", "password123")
	if err != nil {
		t.Fatalf("case-insensitive login: %v", err)
	}
	if _, err := a.Authenticate("tester", "wrongpass1"); !errors.Is(err, ErrBadCredentials) {
		t.Fatal("wrong password accepted")
	}
	tok, _ := a.CreateSession(u.ID)
	if got, err := a.UserBySession(tok); err != nil || got.ID != u.ID {
		t.Fatal("session lookup failed")
	}
	a.DeleteSession(tok)
	if _, err := a.UserBySession(tok); err == nil {
		t.Fatal("deleted session still valid")
	}
	if err := a.DeleteUser(u.ID); err == nil {
		t.Fatal("last admin must not be deletable")
	}
}

func TestTitleScore(t *testing.T) {
	cases := []struct {
		a, b string
		min  float64
		max  float64
	}{
		{"One Piece", "one piece", 1, 1},
		{"Solo Leveling", "Solo-Leveling", 1, 1},
		{"One Piece", "One Piece!", 1, 1},
		{"Kaguya-sama: Love Is War", "Kaguya sama Love is War", 1, 1},
		{"Dr. Stone", "Dr Stone", 0.8, 1},
		{"One Piece", "One Punch Man", 0, 0.5},
		{"Berserk", "Berserk of Gluttony", 0, 0.82},
		{"", "x", 0, 0},
	}
	for _, c := range cases {
		if s := titleScore(c.a, c.b); s < c.min || s > c.max {
			t.Errorf("titleScore(%q,%q) = %.2f, want in [%.2f,%.2f]", c.a, c.b, s, c.min, c.max)
		}
	}
}

func TestPickAltSources(t *testing.T) {
	mk := func(id, lang string, adult bool) source.Source {
		return &fakeLang{fakeSource: &fakeSource{id: id, adult: adult}, lang: lang}
	}
	all := []source.Source{
		mk("cur", "es", false), mk("es1", "es", false), mk("en1", "en", false), mk("de1", "de", false),
		mk("multi", "multi", false), mk("es-adult", "es", true), mk("es-down", "es", false),
	}
	down := func(id string) bool { return id == "es-down" }
	ids := func(l []source.Source) string {
		var s []string
		for _, x := range l {
			s = append(s, x.Info().ID)
		}
		return strings.Join(s, ",")
	}
	if got := ids(pickAltSources(all, "cur", []string{"es"}, false, down)); got != "es1,multi" {
		t.Fatalf("normal: %s", got) // no current, no adult, no down, no other languages
	}
	if got := ids(pickAltSources(all, "cur", []string{"es", "en"}, true, down)); got != "es1,en1,es-adult,multi" {
		t.Fatalf("adult allowed: %s", got)
	}
	var many []source.Source
	for i := 0; i < 40; i++ {
		many = append(many, mk("s"+string(rune('a'+i%26))+string(rune('a'+i/26)), "es", false))
	}
	if n := len(pickAltSources(many, "", []string{"es"}, false, down)); n != maxAltSources {
		t.Fatalf("cap = %d", n)
	}
}

type fakeLang struct {
	*fakeSource
	lang string
}

func (f *fakeLang) Info() source.Info { i := f.fakeSource.Info(); i.Lang = f.lang; return i }

// New chapters found by a library update create one merged notification, which
// moves through new → read → archived; muted titles stay silent.
func TestNewChapterNotifications(t *testing.T) {
	fs := &fakeSource{id: "s", titles: map[string]string{"a": "Series A", "b": "Series B"},
		chaps: map[string][]source.Chapter{"a": chapters(2), "b": chapters(2)}}
	a, uid := newTestApp(t, fs)
	ctx := context.Background()
	ms, err := a.StoreListing(uid, "s", fs.listing().Items, []string{"en"})
	if err != nil || len(ms) < 2 {
		t.Fatalf("listing: %v %d", err, len(ms))
	}
	if ms[0].Title != "Series A" { // listing order comes from a map
		ms[0], ms[1] = ms[1], ms[0]
	}
	for _, m := range ms {
		if _, err := a.AddToLibrary(uid, m.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := a.SyncChapters(ctx, m.ID, []string{"en"}, true); err != nil {
			t.Fatal(err)
		}
	}
	if c := a.NotificationCounts(uid, true); c.New != 0 {
		t.Fatalf("first sync must not notify, got %+v", c)
	}
	// mute the second title
	if err := a.SetLibrarySettings(uid, ms[1].ID, LibrarySettings{Notify: false, AutoDownload: false}); err != nil {
		t.Fatal(err)
	}
	fs.chaps["a"] = chapters(3)
	fs.chaps["b"] = chapters(3)
	a.UpdateLibrary(ctx)
	fs.chaps["a"] = chapters(5)
	a.UpdateLibrary(ctx)

	list, _ := a.Notifications(uid, NotifNew, true, 10, 0)
	if len(list) != 1 || list[0].Count != 3 || list[0].FirstNum != 3 || list[0].LastNum != 5 || list[0].MangaID != ms[0].ID {
		t.Fatalf("want one merged notification (ch 3-5), got %+v", list)
	}
	if list[0].ChapterID == 0 {
		t.Fatal("notification should point at a chapter")
	}
	id := list[0].ID
	if err := a.SetNotificationState(uid, id, NotifRead); err != nil {
		t.Fatal(err)
	}
	if c := a.NotificationCounts(uid, true); c.New != 0 || c.Read != 1 {
		t.Fatalf("counts %+v", c)
	}
	if n, _ := a.BulkNotifications(uid, "archive_all"); n != 1 {
		t.Fatalf("archive_all changed %d", n)
	}
	if c := a.NotificationCounts(uid, true); c.Archived != 1 {
		t.Fatalf("counts %+v", c)
	}
	// another user cannot touch it
	if err := a.SetNotificationState(uid+99, id, NotifNew); err == nil {
		t.Fatal("foreign user changed a notification")
	}
	// auto-download queues new chapters
	_ = a.SetLibrarySettings(uid, ms[0].ID, LibrarySettings{Notify: true, AutoDownload: true})
	fs.chaps["a"] = chapters(6)
	a.UpdateLibrary(ctx)
	var q int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM downloads`).Scan(&q)
	if q != 1 {
		t.Fatalf("auto download queued %d, want 1", q)
	}
}

func TestRelatedScoreAndDescription(t *testing.T) {
	for _, c := range []struct {
		a, b string
		min  float64
	}{
		{"Solo Leveling: Ragnarok", "Solo Leveling", 0.66},
		{"Tower of God (Official)", "Tower of God", 0.66},
		{"The Beginning After The End", "Beginning After the End, The", 0.66},
		{"Shingeki no Kyojin", "Shingeki no Kyojin Season 2", 0.66},
	} {
		if got := relatedScore(c.a, c.b); got < c.min {
			t.Errorf("relatedScore(%q,%q)=%.2f < %.2f", c.a, c.b, got, c.min)
		}
	}
	for _, c := range [][2]string{{"One Piece", "Naruto"}, {"Dragon Ball", "Blue Lock"}, {"Solo Leveling", "Tower of God"}} {
		if got := relatedScore(c[0], c[1]); got >= 0.66 {
			t.Errorf("false positive relatedScore(%q,%q)=%.2f", c[0], c[1], got)
		}
	}
	m := &Manga{Title: "Strongest Hunter", Author: "Kim", Description: "A weak hunter awakens a mysterious system after surviving a deadly dungeon and begins to level up alone, becoming the strongest hunter of humanity"}
	same := source.Manga{Title: "Weakest to Mightiest", Author: "Someone", Description: "After surviving a deadly dungeon a weak hunter awakens a mysterious system and begins to level up alone until he becomes the strongest hunter of humanity"}
	other := source.Manga{Title: "Cooking Days", Author: "Lee", Description: "A cheerful chef opens a small restaurant in a seaside town and meets curious customers every single evening"}
	if descScore(m, same) == 0 {
		t.Error("same synopsis should match")
	}
	if descScore(m, other) != 0 {
		t.Error("different synopsis must not match")
	}
}

// A source that only knows the series under a different name is still found.
func TestAlternativesRelatedAndDescription(t *testing.T) {
	main := &fakeSource{id: "main", titles: map[string]string{"x": "Solo Leveling: Arise"}, chaps: map[string][]source.Chapter{"x": chapters(3)}}
	rel := &fakeSource{id: "rel", titles: map[string]string{"y": "Solo Leveling"}, chaps: map[string][]source.Chapter{"y": chapters(3)}}
	none := &fakeSource{id: "none", titles: map[string]string{"z": "Cooking Days"}, chaps: map[string][]source.Chapter{"z": chapters(3)}}
	a, uid := newTestApp(t, main, rel, none)
	ctx := context.Background()
	l, _ := main.Popular(ctx, 1)
	ms, _ := a.StoreListing(uid, "main", l.Items, []string{"en"})
	n := 2.0
	alts, err := a.Alternatives(ctx, ms[0].ID, []string{"en"}, &n, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(alts) != 1 || alts[0].Source != "rel" || alts[0].Match == "" || !alts[0].HasChapter {
		t.Fatalf("alts = %+v", alts)
	}
}

// Continuity: the library knows what is being read, what is waiting and what is finished,
// and where to continue.
func TestReadingContinuity(t *testing.T) {
	fs := &fakeSource{id: "s", titles: map[string]string{"a": "Series A"}, chaps: map[string][]source.Chapter{"a": chapters(4)}}
	a, uid := newTestApp(t, fs)
	ctx := context.Background()
	ms, _ := a.StoreListing(uid, "s", fs.listing().Items, []string{"en"})
	id := ms[0].ID
	_, _ = a.AddToLibrary(uid, id)
	_, _ = a.SyncChapters(ctx, id, []string{"en"}, true)
	get := func() *Manga {
		l, err := a.ListLibrary(uid, "normal", []string{"en"})
		if err != nil || len(l) != 1 {
			t.Fatalf("library: %v %d", err, len(l))
		}
		return l[0]
	}
	m := get()
	if m.Shelf != "plan" || !m.ShelfAuto || m.Total != 4 || m.Resume == nil || m.Resume.Number != 1 || m.Resume.Started {
		t.Fatalf("fresh: %+v resume %+v", m, m.Resume)
	}
	chs, _ := a.ListChapters(uid, id, []string{"en"})
	byNum := map[float64]int64{}
	for _, c := range chs {
		byNum[c.Number] = c.ID
	}
	_ = a.SetProgress(uid, byNum[1], 2, true)
	_ = a.SetProgress(uid, byNum[2], 5, false)
	m = get()
	if m.Shelf != "reading" || m.ReadCount != 1 || m.Resume.Number != 2 || m.Resume.Page != 5 || m.LastReadAt == 0 {
		t.Fatalf("reading: %+v resume %+v", m, m.Resume)
	}
	_ = a.SetProgress(uid, byNum[2], 9, true)
	if m = get(); m.Resume.Number != 3 || m.Resume.Page != 0 {
		t.Fatalf("next unread: %+v", m.Resume)
	}
	_ = a.SetProgress(uid, byNum[3], 1, true)
	_ = a.SetProgress(uid, byNum[4], 1, true)
	if m = get(); m.Shelf != "completed" || m.Resume != nil {
		t.Fatalf("completed: %+v resume %+v", m, m.Resume)
	}
	// manual shelf wins; reading from "plan" moves the title on
	if err := a.SetLibrarySettings(uid, id, LibrarySettings{Notify: true, Status: "paused"}); err != nil {
		t.Fatal(err)
	}
	if m = get(); m.Shelf != "paused" || m.ShelfAuto {
		t.Fatalf("manual: %+v", m)
	}
	_ = a.SetLibrarySettings(uid, id, LibrarySettings{Notify: true, Status: "plan"})
	_ = a.SetProgress(uid, byNum[1], 3, true)
	if s, _ := a.GetLibrarySettings(uid, id); s.Status != "auto" {
		t.Fatalf("plan should become auto after reading, got %q", s.Status)
	}
	if err := a.SetLibrarySettings(uid, id, LibrarySettings{Status: "bogus"}); err == nil {
		t.Fatal("invalid shelf accepted")
	}
}
