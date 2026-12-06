// Package source defines the plugin interface for manga sources and ships
// the built-in implementations (MangaDex, local files, declarative scrapers).
package source

import (
	"context"
	"errors"
	"io"
	"strings"
)

var ErrUnsupported = errors.New("operation not supported by this source")

type Info struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Lang    string `json:"lang"`
	Kind    string `json:"kind"` // api | scraper | local
	BaseURL string `json:"baseUrl,omitempty"`
	Latest  bool   `json:"latest"`
	Adult   bool   `json:"adult"` // every title of this source is +18
}

type Manga struct {
	Ref         string   `json:"ref"`
	Title       string   `json:"title"`
	Cover       string   `json:"cover"` // opaque ref resolved by Source.Image
	Description string   `json:"description,omitempty"`
	Author      string   `json:"author,omitempty"`
	Artist      string   `json:"artist,omitempty"`
	Status      string   `json:"status,omitempty"`
	Genres      []string `json:"genres,omitempty"`
	Adult       bool     `json:"adult"`
}

type Chapter struct {
	Ref         string
	Title       string
	Number      float64
	Volume      string
	Lang        string
	Scanlator   string
	PublishedAt int64
	PageCount   int
}

type Listing struct {
	Items   []Manga
	HasNext bool
}

type Image struct {
	Body        io.ReadCloser
	ContentType string
}

// Source is implemented by every manga provider.
type Source interface {
	Info() Info
	Popular(ctx context.Context, page int) (Listing, error)
	Latest(ctx context.Context, page int) (Listing, error)
	Search(ctx context.Context, query string, page int) (Listing, error)
	Details(ctx context.Context, ref string) (Manga, error)
	Chapters(ctx context.Context, ref string, langs []string) ([]Chapter, error)
	// Pages returns opaque refs, one per page, resolved later by Image.
	Pages(ctx context.Context, chapterRef string) ([]string, error)
	Image(ctx context.Context, ref string) (*Image, error)
}

type ctxKey int

const (
	adultKey ctxKey = 1
	langsKey ctxKey = 2
)

// WithLangs tells sources which chapter languages the user reads, so listings
// can skip series that have nothing in those languages.
func WithLangs(ctx context.Context, langs []string) context.Context {
	return context.WithValue(ctx, langsKey, langs)
}

// LangsFrom returns the languages set with WithLangs (may be empty).
func LangsFrom(ctx context.Context) []string {
	v, _ := ctx.Value(langsKey).([]string)
	return v
}

// WithAdult tells sources whether +18 content may be returned.
func WithAdult(ctx context.Context, allow bool) context.Context {
	return context.WithValue(ctx, adultKey, allow)
}

// AdultAllowed reports whether +18 content is allowed for this request.
func AdultAllowed(ctx context.Context) bool {
	v, _ := ctx.Value(adultKey).(bool)
	return v
}

// LangMatches reports whether a source written in srcLang is relevant for a
// reader who chose want ("" = every language). Multi-language sources always match.
func LangMatches(srcLang, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return true
	}
	base := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		if i := strings.IndexAny(s, "-_"); i > 0 {
			s = s[:i]
		}
		return s
	}
	switch base(srcLang) {
	case "", "all", "multi", "mul", "other":
		return true
	}
	return base(srcLang) == base(want)
}

// LangMatchesInfo is the strict variant of LangMatches for mixed listings: a
// multi-language bridge source (Suwayomi "all") cannot filter by language, so it
// is left out whenever the reader picked a specific language. Native sources
// such as MangaDex apply the language themselves and stay in.
func LangMatchesInfo(i Info, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return true
	}
	if i.Kind == "bridge" {
		switch strings.ToLower(strings.TrimSpace(i.Lang)) {
		case "", "all", "multi", "mul", "other":
			return false
		}
	}
	return LangMatches(i.Lang, want)
}
