package app

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"mangaku/internal/source"
)

// Alt is the same series found in another source. When the requested chapter
// number exists there, ChapterID points straight to it so the reader can jump
// to the exact chapter the user was trying to open.
type Alt struct {
	MangaID       int64   `json:"mangaId"`
	Source        string  `json:"source"`
	SourceName    string  `json:"sourceName"`
	Title         string  `json:"title"`
	Score         float64 `json:"score"`
	Match         string  `json:"match"` // exact | related | description
	HasChapter    bool    `json:"hasChapter"`
	ChapterID     int64   `json:"chapterId,omitempty"`
	ChapterNumber float64 `json:"chapterNumber,omitempty"`
	ChapterTitle  string  `json:"chapterTitle,omitempty"`
	Chapters      int     `json:"chapters"`
	Downloaded    bool    `json:"downloaded,omitempty"`
}

type altEntry struct {
	alts []Alt
	exp  time.Time
}

// minAltScore is the title similarity needed to treat two entries as one series.
const minAltScore = 0.82

// Alternatives looks for the same manga in every other source. If chapter is
// non-nil, it also looks for that chapter number in each candidate.
func (a *App) Alternatives(ctx context.Context, mangaID int64, langs []string, chapter *float64, allowAdult bool) ([]Alt, error) {
	m, err := a.GetManga(0, mangaID, nil)
	if err != nil {
		return nil, err
	}
	if m.Description == "" || m.DetailsAt == 0 { // synopsis/author feed the last-resort matching
		dctx, dcancel := context.WithTimeout(ctx, 15*time.Second)
		_ = a.EnsureDetails(dctx, m, false)
		dcancel()
		if m2, err := a.GetManga(0, mangaID, nil); err == nil {
			m = m2
		}
	}
	chKey := "-"
	if chapter != nil {
		chKey = fmt.Sprint(*chapter)
	}
	key := fmt.Sprintf("%d|%s|%s|%v", mangaID, chKey, strings.Join(langs, ","), allowAdult)
	a.altMu.Lock()
	if e, ok := a.alts[key]; ok && time.Now().Before(e.exp) {
		a.altMu.Unlock()
		return e.alts, nil
	}
	a.altMu.Unlock()

	sctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	sctx = source.WithLangs(source.WithAdult(sctx, allowAdult || m.Adult), langs)

	out := a.searchPhases(sctx, m, langs, chapter, pickAltSources(a.Sources.List(), m.Source, langs, allowAdult || m.Adult, a.isDown))
	sort.Slice(out, func(i, j int) bool {
		if out[i].Downloaded != out[j].Downloaded {
			return out[i].Downloaded
		}
		if out[i].HasChapter != out[j].HasChapter {
			return out[i].HasChapter
		}
		if ri, rj := matchRank(out[i].Match), matchRank(out[j].Match); ri != rj {
			return ri < rj
		}
		return out[i].Score > out[j].Score
	})
	if out == nil {
		out = []Alt{}
	}
	a.altMu.Lock()
	a.alts[key] = altEntry{alts: out, exp: time.Now().Add(10 * time.Minute)}
	if len(a.alts) > 200 {
		for k, e := range a.alts {
			if time.Now().After(e.exp) {
				delete(a.alts, k)
			}
		}
	}
	a.altMu.Unlock()
	return out, nil
}

// VerifyReaderAlternatives checks the first image before offering a substitute.
func (a *App) VerifyReaderAlternatives(ctx context.Context, userID int64, alts []Alt, allowAdult bool) []Alt {
	out := append([]Alt{}, alts...)
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var probes sync.WaitGroup
	checked := 0
	for i, alt := range out {
		if !alt.HasChapter {
			continue
		}
		out[i].HasChapter = false
		if checked >= 8 {
			continue
		}
		checked++
		probes.Go(func() {
			c, err := a.GetChapter(userID, alt.ChapterID)
			if err != nil || c.IsPlaceholder() {
				return
			}
			m, err := a.GetManga(userID, c.MangaID, nil)
			if err != nil || (m.Adult && !allowAdult) {
				return
			}
			count, err := a.PageCount(ctx, c, m)
			if err != nil || count == 0 {
				return
			}
			if _, err := a.PageFile(ctx, c, m, 0); err == nil {
				out[i].HasChapter = true
			}
		})
	}
	probes.Wait()
	return out
}

// normTitle lowercases and keeps only letters and digits.
func normTitle(s string) []string {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return words
}

// titleScore returns a 0..1 similarity between two manga titles.
func titleScore(a, b string) float64 {
	wa, wb := normTitle(a), normTitle(b)
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	ja, jb := strings.Join(wa, ""), strings.Join(wb, "")
	if ja == jb {
		return 1
	}
	set := map[string]bool{}
	for _, w := range wa {
		set[w] = true
	}
	inter := 0
	setB := map[string]bool{}
	for _, w := range wb {
		if setB[w] {
			continue
		}
		setB[w] = true
		if set[w] {
			inter++
		}
	}
	union := len(set) + len(setB) - inter
	jacc := float64(inter) / float64(union)
	// one title containing the other (e.g. subtitle differences)
	short, long := ja, jb
	if len(short) > len(long) {
		short, long = long, short
	}
	if len(short) >= 6 && strings.Contains(long, short) && float64(len(short)) >= 0.7*float64(len(long)) {
		jacc = math.Max(jacc, 0.9)
	}
	return jacc
}

// maxAltSources bounds how many sources are searched for alternatives, so a
// bridge with 100+ sources does not turn one failed chapter into 100 searches.
const maxAltSources = 24

// pickAltSources chooses which sources to search: never the current one, never
// +18-only sources unless allowed, skipping ones that are down, and preferring
// sources in the user's languages (then multi-language, then the rest).
func pickAltSources(all []source.Source, current string, langs []string, allowAdult bool, down func(string) bool) []source.Source {
	rank := func(info source.Info) int {
		l := strings.ToLower(info.Lang)
		for _, want := range langs {
			w := strings.ToLower(want)
			if l == w || strings.HasPrefix(l, w+"-") || strings.HasPrefix(w, l+"-") {
				return 0
			}
		}
		if l == "multi" || l == "" {
			return 1
		}
		return 2
	}
	var out []source.Source
	for _, s := range all {
		info := s.Info()
		if info.ID == current || (info.Adult && !allowAdult) || down(info.ID) || rank(info) == 2 {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i].Info()), rank(out[j].Info())
		if ri != rj {
			return ri < rj
		}
		priority := func(id string) bool { return id == "sw-5943212552955476721" || id == "sw-1596411039134168890" }
		return priority(out[i].Info().ID) && !priority(out[j].Info().ID)
	})
	if len(out) > maxAltSources {
		out = out[:maxAltSources]
	}
	return out
}

// PlaceholderAlternatives uses exact catalog matches before searching remote sources.
func (a *App) PlaceholderAlternatives(ctx context.Context, userID, mangaID int64, langs []string, allowAdult bool) ([]Alt, error) {
	m, err := a.GetManga(userID, mangaID, nil)
	if err != nil {
		return nil, err
	}
	alts, err := a.knownExactAlternatives(ctx, m, langs, allowAdult)
	if err != nil {
		return nil, err
	}
	if len(alts) == 0 {
		return a.Alternatives(ctx, mangaID, langs, nil, allowAdult)
	}
	for i := range alts {
		alt := &alts[i]
		chapters, err := a.ListChapters(userID, alt.MangaID, langs)
		if err != nil {
			return nil, err
		}
		alt.Chapters = len(chapters)
		for j := len(chapters) - 1; j >= 0; j-- {
			ch := chapters[j]
			if ch.Number <= 0 || ch.IsPlaceholder() {
				continue
			}
			alt.HasChapter, alt.ChapterID, alt.ChapterNumber, alt.ChapterTitle = true, ch.ID, ch.Number, ch.Title
			alt.Downloaded = ch.Download == "done"
			break
		}
	}
	return alts, nil
}

func (a *App) knownExactAlternatives(ctx context.Context, m *Manga, langs []string, allowAdult bool) ([]Alt, error) {
	rows, err := a.DB.QueryContext(ctx, "SELECT id, source, title FROM manga WHERE source<>? AND lower(trim(title))=lower(trim(?)) AND (adult=0 OR ?) AND (author='' OR ?='' OR lower(trim(author))=lower(trim(?))) ORDER BY id LIMIT 24", m.Source, m.Title, allowAdult, m.Author, m.Author)
	if err != nil {
		return nil, err
	}
	alts := []Alt{}
	for rows.Next() {
		var alt Alt
		if err := rows.Scan(&alt.MangaID, &alt.Source, &alt.Title); err != nil {
			rows.Close()
			return nil, err
		}
		src, ok := a.Sources.Get(alt.Source)
		if !ok {
			continue
		}
		info := src.Info()
		if info.Adult && !allowAdult {
			continue
		}
		matchesLanguage := len(langs) == 0
		for _, lang := range langs {
			matchesLanguage = matchesLanguage || source.LangMatchesInfo(info, lang)
		}
		if !matchesLanguage {
			continue
		}
		alt.SourceName, alt.Match, alt.Score = info.Name, "exact", 1
		alts = append(alts, alt)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return alts, nil
}

func (a *App) ChapterBackups(ctx context.Context, userID int64, m *Manga, langs []string, number float64, allowAdult bool) ([]Alt, error) {
	alts, err := a.knownExactAlternatives(ctx, m, langs, allowAdult)
	if err != nil {
		return nil, err
	}
	for i := range alts {
		alt := &alts[i]
		chapters, err := a.ListChapters(userID, alt.MangaID, langs)
		if err != nil {
			continue
		}
		for _, c := range chapters {
			if math.Abs(c.Number-number) < 1e-6 {
				alt.HasChapter = true
				alt.ChapterID = c.ID
				alt.ChapterNumber = c.Number
				alt.ChapterTitle = c.Title
				alt.Downloaded = c.Download == "done"
				break
			}
		}
	}
	checked := a.VerifyReaderAlternatives(ctx, userID, alts, allowAdult)
	for _, alt := range checked {
		if alt.HasChapter {
			return checked, nil
		}
	}
	remote, err := a.Alternatives(ctx, m.ID, langs, &number, allowAdult)
	if err != nil {
		return checked, err
	}
	seen := map[int64]bool{}
	for _, alt := range checked {
		seen[alt.MangaID] = true
	}
	verified := a.VerifyReaderAlternatives(ctx, userID, remote, allowAdult)
	for _, alt := range verified {
		if alt.Match == "exact" && !strings.EqualFold(strings.TrimSpace(m.Title), strings.TrimSpace(alt.Title)) {
			alt.Match = "related"
		}
		if !seen[alt.MangaID] {
			checked = append(checked, alt)
			seen[alt.MangaID] = true
		} else if alt.HasChapter {
			for i := range checked {
				if checked[i].MangaID == alt.MangaID {
					checked[i] = alt
					break
				}
			}
		}
	}
	return checked, nil
}
