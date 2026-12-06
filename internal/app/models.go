// Package app contains the business logic shared by the HTTP server and the
// background workers: storage, media cache, downloads, sync and alternatives.
package app

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Manga struct {
	ID          int64    `json:"id"`
	Source      string   `json:"source"`
	SourceName  string   `json:"sourceName,omitempty"`
	Ref         string   `json:"-"`
	CoverRef    string   `json:"-"`
	Cover       string   `json:"cover"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Author      string   `json:"author"`
	Artist      string   `json:"artist"`
	Status      string   `json:"status"`
	Genres      []string `json:"genres"`
	Adult       bool     `json:"adult"`
	Zone        string   `json:"zone"` // "" (not in library) | normal | adult
	InLibrary   bool     `json:"inLibrary"`
	Unread      int      `json:"unread"`
	Downloaded  int      `json:"downloaded"` // chapters available offline on the server
	// Reading continuity (library listings only)
	Shelf       string  `json:"shelf,omitempty"`      // reading | plan | completed | paused | dropped
	ShelfAuto   bool    `json:"shelfAuto,omitempty"`  // shelf derived from progress rather than chosen
	Total       int     `json:"total,omitempty"`      // chapters in the reader's languages
	ReadCount   int     `json:"readCount,omitempty"`  // chapters read
	LastReadAt  int64   `json:"lastReadAt,omitempty"` // unix time of the last reading activity
	Resume      *Resume `json:"resume,omitempty"`     // where to continue
	DetailsAt   int64   `json:"-"`
	ChaptersAt  int64   `json:"-"`
	SyncedLangs string  `json:"-"`
}

type Chapter struct {
	ID          int64   `json:"id"`
	MangaID     int64   `json:"mangaId"`
	Ref         string  `json:"-"`
	Title       string  `json:"title"`
	Number      float64 `json:"number"`
	Volume      string  `json:"volume"`
	Lang        string  `json:"lang"`
	Scanlator   string  `json:"scanlator"`
	PublishedAt int64   `json:"publishedAt"`
	PageCount   int     `json:"pageCount"`
	Page        int     `json:"page"`
	Read        bool    `json:"read"`
	Download    string  `json:"download"` // "" | queued | downloading | done | error
	DlPages     int     `json:"dlPages"`
	DlTotal     int     `json:"dlTotal"`
}

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Created  int64  `json:"createdAt"`
	Email    string `json:"email,omitempty"`
	Verified bool   `json:"verified,omitempty"`
	Locked   bool   `json:"protected,omitempty"` // cuenta de administrador permanente
}

// Prefs are free-form per-user settings; the server only interprets a few keys.
type Prefs map[string]any

func (p Prefs) Langs(def []string) []string {
	if arr, ok := p["languages"].([]any); ok {
		var out []string
		for _, v := range arr {
			if s, ok := v.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return def
}

func (p Prefs) Adult() bool {
	b, _ := p["adultEnabled"].(bool)
	return b
}

func parsePrefs(raw string) Prefs {
	p := Prefs{}
	_ = json.Unmarshal([]byte(raw), &p)
	return p
}

// langClause builds "(<col> = ” OR <col> IN (?,?))" for the given languages.
func langClause(col string, langs []string) (string, []any) {
	if len(langs) == 0 {
		return "1=1", nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(langs)), ",")
	args := make([]any, len(langs))
	for i, l := range langs {
		args[i] = l
	}
	return fmt.Sprintf("(%s = '' OR %s IN (%s))", col, col, ph), args
}

// ContentLang is the language picked in the top bar ("" = all languages).
func (p Prefs) ContentLang() string {
	s, _ := p["contentLang"].(string)
	return strings.ToLower(strings.TrimSpace(s))
}
