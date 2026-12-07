package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
)

// RepairCover validates a replacement before writing its reference to the catalog.
func (a *App) RepairCover(ctx context.Context, mangaID int64, backupRef string) (bool, error) {
	m, err := a.GetManga(0, mangaID, nil)
	if err != nil {
		return false, err
	}
	if globOne(filepath.Join(a.dlDir, "covers", fmt.Sprint(m.ID)+".*")) != "" {
		return false, nil
	}
	var firstErr error
	if m.CoverRef != "" && m.CoverRef != "-" {
		if _, firstErr = a.cachedMedia(ctx, m.Source, m.CoverRef, true); firstErr == nil {
			return false, nil
		}
	}
	src, err := a.source(m.Source)
	if err != nil {
		return false, err
	}
	var candidates []string
	details, detailErr := src.Details(ctx, m.Ref)
	if detailErr == nil && details.Cover != "" && details.Cover != "-" && details.Cover != m.CoverRef {
		candidates = append(candidates, details.Cover)
	}
	if backupRef != "" && backupRef != "-" && (len(candidates) == 0 || candidates[0] != backupRef) {
		candidates = append(candidates, backupRef)
	}
	for _, ref := range candidates {
		if _, err := a.cachedMedia(ctx, m.Source, ref, true); err != nil {
			detailErr = errors.Join(detailErr, err)
			continue
		}
		if ref == m.CoverRef {
			return false, nil
		}
		res, err := a.DB.ExecContext(ctx, "UPDATE manga SET cover_ref=? WHERE id=? AND source=? AND ref=? AND cover_ref=?", ref, m.ID, m.Source, m.Ref, m.CoverRef)
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return false, err
		}
		if n == 0 {
			return false, fmt.Errorf("cover changed during repair")
		}
		return ref != m.CoverRef, nil
	}
	if err := errors.Join(firstErr, detailErr); err != nil {
		return false, err
	}
	return false, ErrNotFound
}
