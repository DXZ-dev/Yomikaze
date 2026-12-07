package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MigrateToEngine reescribe las referencias que Mangaku guardó con ids internos de Suwayomi
// (manga.ref y chapters.ref) por las direcciones propias de cada fuente, que es lo que usa el motor propio.
// Las obras, capítulos, bibliotecas y progreso conservan sus ids: solo cambia la referencia hacia la fuente.
// Se ejecuta una sola vez (deja una marca en el directorio de datos).
func (a *App) MigrateToEngine(ctx context.Context, suwayomiURL, auth string, dry bool) (mangas, chapters int, err error) {
	mark := filepath.Join(a.Cfg.DataDir, "engine-migrated")
	if _, e := os.Stat(mark); e == nil {
		return 0, 0, fmt.Errorf("la migración ya se hizo (existe %s)", mark)
	}
	mURL, err := suwayomiLookup(ctx, suwayomiURL, auth, "mangas", a.DB, `SELECT ref FROM manga WHERE source LIKE 'sw-%'`)
	if err != nil {
		return 0, 0, err
	}
	cURL, err := suwayomiLookup(ctx, suwayomiURL, auth, "chapters", a.DB,
		`SELECT c.ref FROM chapters c JOIN manga m ON m.id=c.manga_id WHERE m.source LIKE 'sw-%'`)
	if err != nil {
		return 0, 0, err
	}
	if dry {
		return len(mURL), len(cURL), nil
	}
	tx, err := a.DB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	load := func(sel string, m map[string]string) ([]migRow, error) {
		rows, err := tx.Query(sel)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var rs []migRow
		for rows.Next() {
			var r migRow
			if err := rows.Scan(&r.id, &r.old); err != nil {
				return nil, err
			}
			if u, ok := m[r.old]; ok && u != "" {
				r.url = u
				rs = append(rs, r)
			}
		}
		return rs, rows.Err()
	}
	apply := func(table string, rs []migRow, extra string) error {
		for _, r := range rs { // 1) referencia temporal: evita choques con UNIQUE mientras se reescribe
			if _, err := tx.Exec(`UPDATE `+table+` SET ref=? WHERE id=?`, "~mig~"+strconv.FormatInt(r.id, 10), r.id); err != nil {
				return err
			}
		}
		for _, r := range rs { // 2) referencia definitiva
			if _, err := tx.Exec(`UPDATE `+table+` SET ref=?`+extra+` WHERE id=?`, r.url, r.id); err != nil {
				return err
			}
		}
		return nil
	}
	mr, err := load(`SELECT id, ref FROM manga WHERE source LIKE 'sw-%'`, mURL)
	if err != nil {
		return 0, 0, err
	}
	// Suwayomi pudo guardar la misma obra dos veces con ids distintos: en el motor la referencia es la url, así que
	// solo puede quedar una. Se conserva la que más uso tiene y se borran las copias que nadie usa.
	if mr, err = dropDuplicateManga(tx, mr); err != nil {
		return 0, 0, err
	}
	cr, err := load(`SELECT c.id, c.ref FROM chapters c JOIN manga m ON m.id=c.manga_id WHERE m.source LIKE 'sw-%'`, cURL)
	if err != nil {
		return 0, 0, err
	}
	// la portada guardada era una ruta de Suwayomi: se vacía y se vuelve a pedir al motor al abrir la obra
	if err := apply("manga", mr, `, cover_ref='', details_at=0`); err != nil {
		return 0, 0, fmt.Errorf("obras: %w", err)
	}
	if err := apply("chapters", cr, ``); err != nil {
		return 0, 0, fmt.Errorf("capítulos: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	_ = os.WriteFile(mark, []byte(time.Now().Format(time.RFC3339)+"\n"), 0o600)
	return len(mr), len(cr), nil
}

// suwayomiLookup devuelve id interno → url para todas las referencias que devuelve sel.
func suwayomiLookup(ctx context.Context, base, auth, field string, db *sql.DB, sel string) (map[string]string, error) {
	rows, err := db.Query(sel)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var r string
		if rows.Scan(&r) == nil {
			if _, e := strconv.Atoi(r); e == nil {
				ids = append(ids, r)
			}
		}
	}
	rows.Close()
	out := make(map[string]string, len(ids))
	hc := &http.Client{Timeout: 60 * time.Second}
	for i := 0; i < len(ids); i += 200 {
		j := min(i+200, len(ids))
		q := fmt.Sprintf(`{%s(filter:{id:{in:[%s]}}){nodes{id url}}}`, field, strings.Join(ids[i:j], ","))
		b, _ := json.Marshal(map[string]any{"query": q})
		req, _ := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(base, "/")+"/api/graphql", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			u, p, _ := strings.Cut(auth, ":")
			req.SetBasicAuth(u, p)
		}
		resp, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		var res struct {
			Data map[string]struct {
				Nodes []struct {
					ID  int    `json:"id"`
					URL string `json:"url"`
				} `json:"nodes"`
			} `json:"data"`
		}
		err = json.NewDecoder(resp.Body).Decode(&res)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, n := range res.Data[field].Nodes {
			out[strconv.Itoa(n.ID)] = n.URL
		}
	}
	if len(out) != len(ids) {
		return nil, fmt.Errorf("Suwayomi no conoce %d de %d referencias de %s", len(ids)-len(out), len(ids), field)
	}
	return out, nil
}

type migRow struct {
	id       int64
	old, url string
}

// dropDuplicateManga elimina las filas repetidas (misma fuente y misma url). Si una copia sobrante está en una
// biblioteca, colección o tiene progreso, no se toca nada y se devuelve un error para decidirlo a mano.
func dropDuplicateManga(tx *sql.Tx, mr []migRow) ([]migRow, error) {
	type key struct{ src, url string }
	src := map[int64]string{}
	rows, err := tx.Query(`SELECT id, source FROM manga WHERE source LIKE 'sw-%'`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var s string
		if rows.Scan(&id, &s) == nil {
			src[id] = s
		}
	}
	rows.Close()
	groups := map[key][]migRow{}
	for _, r := range mr {
		k := key{src[r.id], r.url}
		groups[k] = append(groups[k], r)
	}
	use := func(id int64) (n int) {
		var c int
		for _, q := range []string{
			`SELECT COUNT(*) FROM library WHERE manga_id=?`,
			`SELECT COUNT(*) FROM collection_items WHERE manga_id=?`,
			`SELECT COUNT(*) FROM progress p JOIN chapters c ON c.id=p.chapter_id WHERE c.manga_id=?`,
			`SELECT COUNT(*) FROM downloads d JOIN chapters c ON c.id=d.chapter_id WHERE c.manga_id=?`,
			`SELECT COUNT(*) FROM manga_alts WHERE manga_id=? OR alt_id=?`,
		} {
			args := []any{id}
			if strings.Count(q, "?") == 2 {
				args = append(args, id)
			}
			if tx.QueryRow(q, args...).Scan(&c) == nil {
				n += c
			}
		}
		return n
	}
	drop := map[int64]bool{}
	for k, g := range groups {
		if len(g) < 2 {
			continue
		}
		keep, best := g[0], -1
		for _, r := range g {
			if u := use(r.id); u > best || (u == best && r.id < keep.id) {
				keep, best = r, u
			}
		}
		for _, r := range g {
			if r.id == keep.id {
				continue
			}
			if use(r.id) > 0 {
				return nil, fmt.Errorf("la obra %d está repetida (%s %s) y también se usa: resuélvelo a mano", r.id, k.src, k.url)
			}
			drop[r.id] = true
		}
	}
	var out []migRow
	for _, r := range mr {
		if drop[r.id] {
			if _, err := tx.Exec(`DELETE FROM manga WHERE id=?`, r.id); err != nil {
				return nil, err
			}
			continue
		}
		out = append(out, r)
	}
	return out, nil
}
