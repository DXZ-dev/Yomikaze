package source

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Registry holds all enabled sources.
type Registry struct {
	mu   sync.RWMutex
	by   map[string]Source
	logs *slog.Logger
}

func NewRegistry(log *slog.Logger) *Registry {
	return &Registry{by: map[string]Source{}, logs: log}
}

func (r *Registry) Register(s Source) {
	r.mu.Lock()
	r.by[s.Info().ID] = s
	r.mu.Unlock()
}

// ReplaceGroup swaps every source whose id starts with prefix for srcs.
func (r *Registry) ReplaceGroup(prefix string, srcs []Source) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.by {
		if strings.HasPrefix(id, prefix) {
			delete(r.by, id)
		}
	}
	for _, s := range srcs {
		r.by[s.Info().ID] = s
	}
}

func (r *Registry) Get(id string) (Source, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.by[id]
	return s, ok
}

// List returns sources sorted by kind (api first) then name.
func (r *Registry) List() []Source {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Source, 0, len(r.by))
	for _, s := range r.by {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Info(), out[j].Info()
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}

// LoadDir registers every *.json declarative source found in dir.
// Files whose name contains ".example" or starts with "_" are ignored.
func (r *Registry) LoadDir(dir string) {
	if dir == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		base := filepath.Base(f)
		if strings.HasPrefix(base, "_") || strings.Contains(base, ".example") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			r.logs.Warn("source file unreadable", "file", f, "err", err)
			continue
		}
		var cfg GenericConfig
		if err := json.Unmarshal(data, &cfg); err != nil {
			r.logs.Warn("source file invalid", "file", f, "err", err)
			continue
		}
		s, err := NewGeneric(cfg)
		if err != nil {
			r.logs.Warn("source rejected", "file", f, "err", err)
			continue
		}
		r.Register(s)
		r.logs.Info("loaded source", "id", cfg.ID, "file", base)
	}
}
