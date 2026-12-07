package app

import (
	"context"
	"fmt"
	"path/filepath"
)

// Borrow a cached image only when the title and at least one credited creator match.
func (a *App) alternateCachedCover(ctx context.Context, m *Manga) string {
	rows, err := a.DB.QueryContext(ctx, "SELECT id,source,cover_ref FROM manga WHERE source<>? AND adult=? AND lower(trim(title))=lower(trim(?)) AND ((trim(?)<>'' AND lower(trim(author))=lower(trim(?))) OR (trim(?)<>'' AND lower(trim(artist))=lower(trim(?)))) ORDER BY id LIMIT 12", m.Source, m.Adult, m.Title, m.Author, m.Author, m.Artist, m.Artist)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var src, ref string
		if rows.Scan(&id, &src, &ref) != nil {
			continue
		}
		if p := globOne(filepath.Join(a.dlDir, "covers", fmt.Sprint(id)+".*")); p != "" {
			return p
		}
		if ref == "" || ref == "-" {
			continue
		}
		key := cacheKey(src, ref)
		if p := globOne(filepath.Join(a.cacheDir, key[:2], key+".*")); p != "" {
			return p
		}
	}
	return ""
}
