package app

import (
	"context"
	"testing"

	"mangaku/internal/source"
)

func TestTemplePlaceholdersStayOutOfChapterLists(t *testing.T) {
	ch := append(chapters(1), source.Chapter{Ref: "fake", Number: 9999999, Scanlator: "Temple Scan", Lang: "en"})
	src := &fakeSource{id: "temple", titles: map[string]string{"x": "Example"}, chaps: map[string][]source.Chapter{"x": ch}}
	a, uid := newTestApp(t, src)
	ctx := context.Background()
	id, err := a.UpsertManga("temple", source.Manga{Ref: "x", Title: "Example"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.SyncChapters(ctx, id, []string{"en"}, true); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = a.DB.QueryRow("SELECT count(*) FROM chapters WHERE manga_id=?", id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("import: %d %v", count, err)
	}
	_, err = a.DB.Exec("INSERT INTO chapters(manga_id,ref,number,scanlator,lang) VALUES(?,?,?,?,?)", id, "legacy-fake", 9998000, "Temple Scan", "en")
	if err != nil {
		t.Fatal(err)
	}
	listed, err := a.ListChapters(uid, id, []string{"en"})
	if err != nil || len(listed) != 1 || listed[0].Number != 1 {
		t.Fatalf("visible chapters: %+v %v", listed, err)
	}
	if err = a.DB.QueryRow("SELECT count(*) FROM chapters WHERE manga_id=?", id).Scan(&count); err != nil || count != 2 {
		t.Fatalf("legacy row should be preserved: %d %v", count, err)
	}
	_, next := a.Neighbors(&listed[0], []string{"en"})
	if next != 0 {
		t.Fatalf("unexpected next chapter: %d", next)
	}
}

func TestReaderAlternativesVerifyPageAvailability(t *testing.T) {
	ok := &fakeSource{id: "good", titles: map[string]string{"g": "Example"}, chaps: map[string][]source.Chapter{"g": chapters(1)}}
	empty := &fakeSource{id: "bad", titles: map[string]string{"b": "Example"}, chaps: map[string][]source.Chapter{"b": chapters(1)}}
	empty.noPages.Store(true)
	a, uid := newTestApp(t, ok, empty)
	ctx := context.Background()
	var alts []Alt
	for _, row := range [][2]string{{"good", "g"}, {"bad", "b"}} {
		id, err := a.UpsertManga(row[0], source.Manga{Ref: row[1], Title: "Example"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.SyncChapters(ctx, id, []string{"en"}, true); err != nil {
			t.Fatal(err)
		}
		cs, err := a.ListChapters(uid, id, []string{"en"})
		if err != nil || len(cs) != 1 {
			t.Fatalf("chapters: %+v %v", cs, err)
		}
		alts = append(alts, Alt{Source: row[0], ChapterID: cs[0].ID, MangaID: id, HasChapter: true})
	}
	tested := a.VerifyReaderAlternatives(ctx, uid, alts, false)
	if !tested[0].HasChapter || tested[1].HasChapter || !alts[1].HasChapter {
		t.Fatalf("availability: %+v", tested)
	}
}
