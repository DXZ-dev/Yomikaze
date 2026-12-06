package app

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"

	"mangaku/internal/source"
)

// How a candidate was matched, from most to least reliable.
const (
	MatchExact       = "exact"       // same title
	MatchRelated     = "related"     // similar / alternative name
	MatchDescription = "description" // same synopsis or author
)

func matchRank(m string) int {
	switch m {
	case MatchExact:
		return 0
	case MatchRelated:
		return 1
	}
	return 2
}

type altMatch struct {
	item  source.Manga
	score float64
	kind  string
}

// searchPhases looks for the same series in three passes over the sources:
//  1. the exact title,
//  2. related names (shortened title, key words, names seen in other sources),
//  3. a similar synopsis (or same author with a similar title) among the
//     candidates that phase 2 collected.
//
// A source that already matched is not searched again in later phases.
func (a *App) searchPhases(ctx context.Context, m *Manga, langs []string, chapter *float64, srcs []source.Source) []Alt {
	type state struct {
		s     source.Source
		info  source.Info
		found bool
		cands []source.Manga
	}
	sts := make([]*state, len(srcs))
	for i, s := range srcs {
		sts[i] = &state{s: s, info: s.Info()}
	}
	var (
		mu  sync.Mutex
		out []Alt
	)
	run := func(fn func(st *state)) {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 6)
		for _, st := range sts {
			if st.found {
				continue
			}
			wg.Add(1)
			go func(st *state) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if ctx.Err() != nil {
					return
				}
				fn(st)
			}(st)
		}
		wg.Wait()
	}
	accept := func(st *state, am altMatch) {
		if alt, ok := a.buildAlt(ctx, st.s, st.info, m, am, langs, chapter); ok {
			mu.Lock()
			out = append(out, alt)
			mu.Unlock()
			st.found = true
		}
	}

	// Phase 1: same title.
	run(func(st *state) {
		items, ok := a.searchSource(ctx, st.s, st.info, m.Title)
		if !ok {
			return
		}
		st.cands = append(st.cands, items...)
		if best, sc := bestByTitle(m.Title, items); sc >= minAltScore {
			accept(st, altMatch{best, sc, MatchExact})
		}
	})

	// Phase 2: related names.
	aliases := a.knownNames(m.ID)
	queries := relatedQueries(m.Title, aliases)
	run(func(st *state) {
		for _, q := range queries {
			items, ok := a.searchSource(ctx, st.s, st.info, q)
			if !ok {
				continue
			}
			st.cands = append(st.cands, items...)
			var best source.Manga
			bs := 0.0
			for _, name := range append([]string{m.Title}, aliases...) {
				for _, it := range items {
					if sc := relatedScore(name, it.Title); sc > bs {
						best, bs = it, sc
					}
				}
			}
			if bs >= minRelatedScore {
				accept(st, altMatch{best, bs, MatchRelated})
				return
			}
		}
	})

	// Phase 3: synopsis / author.
	if len(sigWords(m.Description, 4)) >= 8 || strings.TrimSpace(m.Author) != "" {
		run(func(st *state) {
			cands := rankCandidates(m.Title, st.cands, 3)
			for _, c := range cands {
				d := c
				if d.Description == "" && ctx.Err() == nil {
					if full, err := st.s.Details(ctx, c.Ref); err == nil {
						d = full
						if d.Ref == "" {
							d.Ref = c.Ref
						}
						if d.Title == "" {
							d.Title = c.Title
						}
						if d.Cover == "" {
							d.Cover = c.Cover
						}
					}
				}
				if sc := descScore(m, d); sc > 0 {
					accept(st, altMatch{d, sc, MatchDescription})
					return
				}
			}
		})
	}
	return out
}

// searchSource runs one search and flags the source as down on network failure.
func (a *App) searchSource(ctx context.Context, s source.Source, info source.Info, q string) ([]source.Manga, bool) {
	if strings.TrimSpace(q) == "" {
		return nil, false
	}
	res, err := s.Search(ctx, q, 1)
	if err != nil {
		if ctx.Err() == nil && info.Kind != "local" {
			a.markDown(info.ID)
		}
		return nil, false
	}
	return res.Items, true
}

func bestByTitle(title string, items []source.Manga) (source.Manga, float64) {
	var best source.Manga
	bs := 0.0
	for _, it := range items {
		if sc := titleScore(title, it.Title); sc > bs {
			best, bs = it, sc
		}
	}
	return best, bs
}

// rankCandidates keeps the n candidates whose titles resemble the series the most.
func rankCandidates(title string, items []source.Manga, n int) []source.Manga {
	type sc struct {
		m source.Manga
		s float64
	}
	seen := map[string]bool{}
	var list []sc
	for _, it := range items {
		if seen[it.Ref] {
			continue
		}
		seen[it.Ref] = true
		list = append(list, sc{it, math.Max(relatedScore(title, it.Title), 0.01)})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].s > list[j].s })
	var out []source.Manga
	for i := 0; i < len(list) && i < n; i++ {
		out = append(out, list[i].m)
	}
	return out
}

// knownNames returns titles of the same series already seen in other sources.
func (a *App) knownNames(mangaID int64) []string {
	rows, err := a.DB.Query(`SELECT m.title FROM manga_alts x JOIN manga m ON m.id=x.alt_id WHERE x.manga_id=? ORDER BY x.score DESC LIMIT 3`, mangaID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			out = append(out, t)
		}
	}
	return out
}

// buildAlt stores the matched series and, when asked, looks for the chapter in it.
func (a *App) buildAlt(ctx context.Context, s source.Source, info source.Info, m *Manga, am altMatch, langs []string, chapter *float64) (Alt, bool) {
	id, err := a.UpsertManga(info.ID, am.item)
	if err != nil {
		return Alt{}, false
	}
	_, _ = a.DB.Exec(`INSERT INTO manga_alts(manga_id,alt_id,score) VALUES(?,?,?) ON CONFLICT DO UPDATE SET score=excluded.score`, m.ID, id, am.score)
	alt := Alt{MangaID: id, Source: info.ID, SourceName: info.Name, Title: am.item.Title, Score: am.score, Match: am.kind}
	if chapter == nil {
		return alt, true
	}
	if _, err := a.SyncChapters(ctx, id, langs, false); err != nil {
		return alt, true // series exists but its chapters can't be listed right now
	}
	chs, err := a.ListChapters(0, id, langs)
	if err != nil {
		return alt, true
	}
	alt.Chapters = len(chs)
	for _, c := range chs {
		if math.Abs(c.Number-*chapter) < 1e-6 {
			alt.HasChapter, alt.ChapterID, alt.ChapterNumber, alt.ChapterTitle = true, c.ID, c.Number, c.Title
			alt.Downloaded = c.Download == "done"
			break
		}
	}
	return alt, true
}

// ---------- similarity helpers ----------

const minRelatedScore = 0.66

var (
	reBrackets = regexp.MustCompile(`[\(\[\{][^\)\]\}]*[\)\]\}]`)
	reSeason   = regexp.MustCompile(`(?i)\b(season|temporada|part|parte|vol|volume|volumen|cap|chapter)\s*\d+\b`)
	stopWords  = map[string]bool{}
)

func init() {
	for _, w := range strings.Fields(`the a an of and or to in on at for with from by is are was be it its this that these those
		de la el los las y o un una unos unas del al en con por para sin sobre que se su sus lo le les mi tu
		le les des du et un une dans sur pour par no wa wo ga ni mo to na de ha o kara made desu shi`) {
		stopWords[w] = true
	}
}

// cleanTitle removes brackets, subtitles and season markers: "Foo: The Return (Official)" → "foo".
func cleanTitle(t string) string {
	t = reBrackets.ReplaceAllString(t, " ")
	for _, sep := range []string{":", " - ", " – ", " — ", "|", "~"} {
		if i := strings.Index(t, sep); i > 3 {
			t = t[:i]
		}
	}
	t = reSeason.ReplaceAllString(t, " ")
	return strings.Join(strings.Fields(t), " ")
}

// sigWords are the meaningful words of a text (no stop-words, min length).
func sigWords(s string, minLen int) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range normTitle(s) {
		if len([]rune(w)) < minLen || stopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// relatedQueries builds up to 3 distinct search strings different from the full title.
func relatedQueries(title string, aliases []string) []string {
	seen := map[string]bool{strings.ToLower(strings.TrimSpace(title)): true}
	var out []string
	add := func(q string) {
		q = strings.TrimSpace(q)
		if k := strings.ToLower(q); len([]rune(q)) >= 3 && !seen[k] {
			seen[k] = true
			out = append(out, q)
		}
	}
	add(cleanTitle(title))
	if w := sigWords(cleanTitle(title), 2); len(w) > 2 {
		add(strings.Join(w[:2], " "))
		add(strings.Join(w[:3], " "))
	} else if len(w) > 0 {
		add(strings.Join(w, " "))
	}
	for _, al := range aliases {
		add(cleanTitle(al))
	}
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

func trigrams(s string) map[string]int {
	r := []rune(strings.Join(normTitle(s), " "))
	out := map[string]int{}
	for i := 0; i+3 <= len(r); i++ {
		out[string(r[i:i+3])]++
	}
	return out
}

func dice(a, b string) float64 {
	ta, tb := trigrams(a), trigrams(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter, na, nb := 0, 0, 0
	for k, v := range ta {
		na += v
		if w, ok := tb[k]; ok {
			inter += min(v, w)
		}
	}
	for _, v := range tb {
		nb += v
	}
	return 2 * float64(inter) / float64(na+nb)
}

// relatedScore compares two titles tolerantly: cleaned forms, shared key words
// and character-level similarity (typos, transliterations, small rewordings).
func relatedScore(a, b string) float64 {
	best := titleScore(a, b)
	if ca, cb := cleanTitle(a), cleanTitle(b); ca != "" && cb != "" {
		best = math.Max(best, titleScore(ca, cb)*0.97)
	}
	wa, wb := sigWords(a, 2), sigWords(b, 2)
	if len(wa) > 0 && len(wb) > 0 {
		set := map[string]bool{}
		for _, w := range wa {
			set[w] = true
		}
		shared := 0
		for _, w := range wb {
			if set[w] {
				shared++
			}
		}
		if shared >= 2 {
			best = math.Max(best, 0.9*float64(shared)/float64(min(len(wa), len(wb))))
		}
	}
	if d := dice(a, b); d >= 0.72 {
		best = math.Max(best, d*0.95)
	}
	return best
}

// descScore returns >0 when the candidate looks like the same series judging by
// its synopsis (or, failing that, by author + a loosely similar title).
func descScore(m *Manga, c source.Manga) float64 {
	wa, wb := sigWords(m.Description, 4), sigWords(c.Description, 4)
	if len(wa) >= 8 && len(wb) >= 8 {
		set := map[string]bool{}
		for _, w := range wa {
			set[w] = true
		}
		shared := 0
		for _, w := range wb {
			if set[w] {
				shared++
			}
		}
		cos := float64(shared) / math.Sqrt(float64(len(wa))*float64(len(wb)))
		if shared >= 6 && cos >= 0.3 {
			return math.Min(0.8, 0.4+cos/2)
		}
	}
	au, cu := strings.ToLower(strings.TrimSpace(m.Author)), strings.ToLower(strings.TrimSpace(c.Author))
	if au != "" && au == cu && relatedScore(m.Title, c.Title) >= 0.4 {
		return 0.6
	}
	return 0
}
