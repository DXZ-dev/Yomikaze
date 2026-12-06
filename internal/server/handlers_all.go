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

// exploreAll merges popular/latest/search results of every source that matches
// the reader's language (and zone), so one screen shows "everything".
func (s *Server) exploreAll(w http.ResponseWriter, r *http.Request, u *app.User) {
	kind := r.PathValue("kind")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if kind != "popular" && kind != "latest" && kind != "search" {
		s.fail(w, 404, "listado desconocido")
		return
	}
	if kind == "search" && q == "" {
		s.fail(w, 400, "falta el texto de búsqueda")
		return
	}
	p := s.app.GetPrefs(u.ID)
	zone := r.URL.Query().Get("zone") // "", normal, adult
	page := atoiDef(r.URL.Query().Get("page"), 1)
	want := p.ContentLang()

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

	langs := s.langs(p)
	base := source.WithLangs(source.WithAdult(r.Context(), p.Adult()), langs)
	budget := 3 * time.Second
	if kind == "search" {
		budget = 5 * time.Second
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
	out := []*app.Manga{}
	var failed []string
	next := false
	for _, r := range results {
		if r.err != nil {
			s.log.Warn("explore all: source failed", "source", r.info.ID, "err", r.err)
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
			key := strings.Join(strings.Fields(strings.ToLower(m.Title)), " ")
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
