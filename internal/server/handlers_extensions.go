package server

import (
	"net/http"
	"slices"

	"mangaku/internal/app"
	"mangaku/internal/source"
)

func (s *Server) listExtensions(w http.ResponseWriter, r *http.Request, _ *app.User) {
	cfg := s.app.Cfg
	if cfg.EngineURL == "" && cfg.SuwayomiURL == "" {
		s.fail(w, 503, "No hay un motor de extensiones configurado")
		return
	}
	entries, err := s.extensionCatalog(r)
	if err != nil {
		s.log.Warn("extension list", "err", err)
		s.fail(w, 502, "no se pudo consultar el catálogo de extensiones")
		return
	}
	s.json(w, 200, map[string]any{"extensions": entries})
}

func (s *Server) changeExtension(w http.ResponseWriter, r *http.Request, _ *app.User) {
	cfg := s.app.Cfg
	if cfg.EngineURL == "" && cfg.SuwayomiURL == "" {
		s.fail(w, 503, "No hay un motor de extensiones configurado")
		return
	}
	if !s.extensionMu.TryLock() {
		s.fail(w, 409, "hay otro cambio de extensión en curso")
		return
	}
	defer s.extensionMu.Unlock()
	pkg := r.PathValue("pkg")
	install := r.Method == http.MethodPost
	entries, err := s.extensionCatalog(r)
	if err != nil {
		s.fail(w, 502, "no se pudo consultar el catálogo de extensiones")
		return
	}
	i := slices.IndexFunc(entries, func(entry source.SuwayomiExtension) bool { return entry.Package == pkg })
	if i < 0 {
		s.fail(w, 404, "extensión no encontrada")
		return
	}
	if entries[i].Installed != install {
		var err error
		if cfg.EngineURL != "" {
			err = source.SetEngineExtension(r.Context(), cfg.EngineURL, pkg, install)
		} else {
			err = source.SetSuwayomiExtension(r.Context(), cfg.SuwayomiURL, cfg.SuwayomiAuth, pkg, install)
		}
		if err != nil {
			s.log.Warn("extension change", "package", pkg, "err", err)
			s.fail(w, 502, "El motor no pudo completar el cambio")
			return
		}
	}
	var sources []source.Source
	if cfg.EngineURL != "" {
		sources, err = source.DiscoverEngine(r.Context(), cfg.EngineURL)
	} else {
		sources, err = source.DiscoverSuwayomi(r.Context(), cfg.SuwayomiURL, cfg.SuwayomiAuth)
	}
	if err == nil {
		s.app.Sources.ReplaceGroup("sw-", sources)
	} else {
		s.log.Warn("extension sources refresh", "err", err)
	}
	s.json(w, 200, map[string]bool{"ok": true, "sourcesRefreshed": err == nil})
}

func (s *Server) extensionCatalog(r *http.Request) ([]source.SuwayomiExtension, error) {
	cfg := s.app.Cfg
	if cfg.EngineURL != "" {
		return source.ListEngineExtensions(r.Context(), cfg.EngineURL)
	}
	return source.ListSuwayomiExtensions(r.Context(), cfg.SuwayomiURL, cfg.SuwayomiAuth)
}
