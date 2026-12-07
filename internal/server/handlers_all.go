package server

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"net/http"

	"mangaku/internal/app"
	"mangaku/internal/source"
)

const (
	allMaxBrowse = 8  // sources queried for popular/latest in the "Todos" view
	allMaxSearch = 24 // sources queried for a search
)

// exploreAll combines stored catalog matches with bounded live source queries.
func (s *Server) exploreAll(w http.ResponseWriter, r *http.Request, u *app.User) {
	kind := r.PathValue("kind")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if kind != "popular" && kind != "latest" && kind != "search" {
		s.fail(w, 404, "listado desconocido")
		return
	}
	if kind == "search" && (q == "" || len(q) > 240) {
		s.fail(w, 400, "escribe un título de hasta 240 caracteres")
		return
	}
	p := s.app.GetPrefs(u.ID)
	zone := r.URL.Query().Get("zone") // "", normal, adult
	page := atoiDef(r.URL.Query().Get("page"), 1)
	preview := kind == "search" && page == 1 && r.URL.Query().Get("preview") == "1"
	want := p.ContentLang()
	langs := s.langs(p)
	var catalog []*app.Manga
	if kind == "search" && page == 1 {
		var exact bool
		catalog, exact = s.catalogMatches(r.Context(), u.ID, q, langs, zone, p.Adult())
		if exact || preview && len(catalog) > 0 {
			s.listingJSON(w, r, map[string]any{"items": catalog, "hasNext": false})
			return
		}
	}

	var cands []source.Source
	for _, src := range s.app.Sources.List() {
		i := src.Info()
		if i.Adult && !p.Adult() || zone == "normal" && i.Adult || zone == "adult" && !i.Adult {
			continue
		}
		if s.app.IsDown(i.ID) || !source.LangMatchesInfo(i, want) || kind == "latest" && !i.Latest {
			continue
		}
		cands = append(cands, src)
	}
	favorites, _ := p["favSources"].([]any)
	scores := make(map[string]int, len(cands))
	for _, src := range cands {
		i := src.Info()
		score := 0
		if i.Kind != "bridge" {
			score -= 8
		}
		if want != "" && !source.LangMatches(i.Lang, "zz") {
			score -= 2
		}
		if slices.Contains(favorites, any(i.ID)) {
			score -= 16
		}
		switch s.app.Health(i.ID).Status {
		case "ok":
			score--
		case "slow":
			score += 3
		case "down":
			score += 12
		}
		scores[i.ID] = score
	}
	sort.SliceStable(cands, func(a, b int) bool { return scores[cands[a].Info().ID] < scores[cands[b].Info().ID] })
	limit := allMaxBrowse
	if kind == "search" {
		limit = allMaxSearch
	}
	if len(cands) > limit {
		cands = cands[:limit]
	}

	base := source.WithLangs(source.WithAdult(r.Context(), p.Adult()), langs)
	budget := 3 * time.Second
	if kind == "search" {
		budget = 5 * time.Second
		if preview {
			budget = 1200 * time.Millisecond
		}
	}
	ctx, cancel := context.WithTimeout(base, budget)
	defer cancel()
	type result struct {
		info  source.Info
		items []*app.Manga
		next  bool
		err   error
	}
	results := make([]result, len(cands))
	var wg sync.WaitGroup
	for i, src := range cands {
		wg.Add(1)
		go func() {
			defer wg.Done()
			info := src.Info()
			res, err := s.sourceListing(ctx, src, kind, q, page, langs, p.Adult())
			// sin resultados con lo escrito tal cual: se reintenta limpio (sin tildes ni signos) para tolerar cómo escriba cada lector
			if kind == "search" && err == nil && len(res.Items) == 0 {
				if nq := normSearch(q); nq != "" && nq != strings.ToLower(q) {
					if r2, e2 := s.sourceListing(ctx, src, kind, nq, page, langs, p.Adult()); e2 == nil {
						res = r2
					}
				}
			}

			if err != nil {
				results[i] = result{info: info, err: err}
				return
			}
			items, _ := s.app.StoreListing(u.ID, info.ID, res.Items, langs)
			results[i] = result{info: info, items: items, next: res.HasNext}
		}()
	}
	wg.Wait()

	// Round-robin merge so no single source floods the page; drop duplicate titles.
	seen := map[string]bool{}
	out := append([]*app.Manga{}, catalog...)
	for _, m := range out {
		seen[normSearch(m.Title)] = true
	}
	var failed []string
	next := false
	for _, r := range results {
		if r.err != nil {
			if !preview {
				s.log.Warn("explore all: source failed", "source", r.info.ID, "err", r.err)
			}
			failed = append(failed, r.info.Name)
		}
		next = next || r.next
	}
	for round := 0; ; round++ {
		added := false
		for _, r := range results {
			if round >= len(r.items) {
				continue
			}
			added = true
			m := r.items[round]
			if m.Adult && !p.Adult() {
				continue
			}
			key := normSearch(m.Title)
			if seen[key] {
				continue
			}
			seen[key] = true
			if m.SourceName == "" {
				m.SourceName = r.info.Name
			}
			out = append(out, m)
		}
		if !added {
			break
		}
	}
	if kind == "search" { // los más parecidos a lo escrito, primero (estable: conserva el orden entre iguales)
		nq := normSearch(q)
		sc := make(map[*app.Manga]float64, len(out))
		for _, m := range out {
			sc[m] = searchScore(m.Title, nq)
		}
		sort.SliceStable(out, func(a, b int) bool { return sc[out[a]] > sc[out[b]] })
	}
	s.listingJSON(w, r, map[string]any{"items": out, "hasNext": next, "failed": failed, "sources": len(cands)})
}

// catalogMatches scans saved titles from every enabled source, including sources
// temporarily unavailable for live requests. Load user-specific metadata only for
// the best matches and never infer adult permissions from the zone filter.
func (s *Server) catalogMatches(ctx context.Context, uid int64, query string, langs []string, zone string, adult bool) ([]*app.Manga, bool) {
	q := normSearch(query)
	if q == "" {
		return nil, false
	}
	compact := strings.ReplaceAll(q, " ", "")
	const eligible = " FROM manga WHERE (NOT adult OR ?) AND (? <> 'normal' OR NOT adult) AND (? <> 'adult' OR adult)"
	const projection = "SELECT id, title, source, adult"
	exact, err := s.app.DB.QueryContext(ctx, projection+eligible+" AND title = ? COLLATE NOCASE", adult, zone, zone, query)
	if err == nil {
		for exact.Next() {
			var id int64
			var title, sourceID string
			var isAdult bool
			if exact.Scan(&id, &title, &sourceID, &isAdult) != nil {
				continue
			}
			src, ok := s.app.Sources.Get(sourceID)
			if !ok || src.Info().Adult && (!adult || zone == "normal") {
				continue
			}
			exact.Close()
			m, err := s.app.GetManga(uid, id, langs)
			if err == nil && m != nil && (adult || !m.Adult) {
				return []*app.Manga{m}, true
			}
			break
		}
		exact.Close()
	}
	rows, err := s.app.DB.QueryContext(ctx, projection+eligible, adult, zone, zone)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	type hit struct {
		id            int64
		title, source string
		exact         bool
	}
	hits := []hit{}
	for rows.Next() {
		var v hit
		var isAdult bool
		if rows.Scan(&v.id, &v.title, &v.source, &isAdult) != nil {
			continue
		}
		normalized := normSearch(v.title)
		if !strings.Contains(strings.ReplaceAll(normalized, " ", ""), compact) {
			continue
		}
		src, ok := s.app.Sources.Get(v.source)
		if !ok || src.Info().Adult && (!adult || zone == "normal") || zone == "adult" && !isAdult {
			continue
		}
		v.exact = normalized == q
		hits = append(hits, v)
	}
	rows.Close()
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].exact != hits[j].exact {
			return hits[i].exact
		}
		if len(hits[i].title) != len(hits[j].title) {
			return len(hits[i].title) < len(hits[j].title)
		}
		return hits[i].id < hits[j].id
	})
	var out []*app.Manga
	seen := make(map[string]bool)
	foundExact := false
	for _, v := range hits {
		if len(out) >= 40 || ctx.Err() != nil {
			break
		}
		key := normSearch(v.title)
		if seen[key] {
			continue
		}
		m, err := s.app.GetManga(uid, v.id, langs)
		if err == nil && m != nil && (adult || !m.Adult) {
			seen[key] = true
			foundExact = foundExact || v.exact
			out = append(out, m)
		}
	}
	return out, foundExact
}
