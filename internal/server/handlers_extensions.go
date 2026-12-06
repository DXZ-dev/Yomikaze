package server

import (
	"net/http"
	"slices"

	"mangaku/internal/app"
	"mangaku/internal/source"
)

func (s *Server) listExtensions(w http.ResponseWriter, r *http.Request, _ *app.User) {
	cfg := s.app.Cfg
	if cfg.SuwayomiURL == "" {
		s.fail(w, 503, "Suwayomi no está configurado")
		return
	}
	entries, err := source.ListSuwayomiExtensions(r.Context(), cfg.SuwayomiURL, cfg.SuwayomiAuth)
	if err != nil {
		s.log.Warn("suwayomi extension list", "err", err)
		s.fail(w, 502, "no se pudo consultar el catálogo de Suwayomi")
		return
	}
	s.json(w, 200, map[string]any{"extensions": entries})
}

func (s *Server) changeExtension(w http.ResponseWriter, r *http.Request, _ *app.User) {
	cfg := s.app.Cfg
	if cfg.SuwayomiURL == "" {
		s.fail(w, 503, "Suwayomi no está configurado")
		return
	}
	if !s.extensionMu.TryLock() {
		s.fail(w, 409, "hay otro cambio de extensión en curso")
		return
	}
	defer s.extensionMu.Unlock()
	pkg := r.PathValue("pkg")
	install := r.Method == http.MethodPost
	entries, err := source.ListSuwayomiExtensions(r.Context(), cfg.SuwayomiURL, cfg.SuwayomiAuth)
	if err != nil {
		s.fail(w, 502, "no se pudo consultar el catálogo de Suwayomi")
		return
	}
	i := slices.IndexFunc(entries, func(entry source.SuwayomiExtension) bool { return entry.Package == pkg })
	if i < 0 {
		s.fail(w, 404, "extensión no encontrada")
		return
	}
	if entries[i].Installed != install {
		if err := source.SetSuwayomiExtension(r.Context(), cfg.SuwayomiURL, cfg.SuwayomiAuth, pkg, install); err != nil {
			s.log.Warn("suwayomi extension change", "package", pkg, "err", err)
			s.fail(w, 502, "Suwayomi no pudo completar el cambio")
			return
		}
	}
	sources, err := source.DiscoverSuwayomi(r.Context(), cfg.SuwayomiURL, cfg.SuwayomiAuth)
	if err == nil {
		s.app.Sources.ReplaceGroup("sw-", sources)
	} else {
		s.log.Warn("suwayomi sources refresh", "err", err)
	}
	s.json(w, 200, map[string]bool{"ok": true, "sourcesRefreshed": err == nil})
}
