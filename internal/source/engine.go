package source

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrEngineBusy reports a full local request queue.
var ErrEngineBusy = errors.New("motor ocupado")

// Engine habla con el motor propio de extensiones (mangaku-engine): cada fuente Tachiyomi/Mihon
// instalada aparece como una fuente normal. Conserva los ids «sw-<id>» para no perder bibliotecas ni progreso.
type Engine struct {
	hc             *http.Client
	base           string
	id, name, lang string
	nsfw, latest   bool
}

type engSource struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Lang   string `json:"lang"`
	NSFW   bool   `json:"nsfw"`
	Latest bool   `json:"latest"`
}

type engManga struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Thumbnail   string   `json:"thumbnail"`
	Author      string   `json:"author"`
	Artist      string   `json:"artist"`
	Description string   `json:"description"`
	Genre       []string `json:"genre"`
	Status      int      `json:"status"`
}

func engineClient() *http.Client { return &http.Client{Timeout: 125 * time.Second} }

func engPost(ctx context.Context, hc *http.Client, base, path string, in any) ([]byte, string, error) {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", base+path, bytes.NewReader(b))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode == http.StatusServiceUnavailable && resp.Header.Get("Retry-After") != "" {
		return nil, "", ErrEngineBusy
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		if e.Error == "" {
			e.Error = fmt.Sprintf("motor: estado %d", resp.StatusCode)
		}
		return nil, "", fmt.Errorf("motor: %s", e.Error)
	}
	return body, resp.Header.Get("Content-Type"), nil
}

// DiscoverEngine devuelve una fuente por cada fuente instalada en el motor.
func DiscoverEngine(ctx context.Context, base string) ([]Source, error) {
	base = strings.TrimRight(base, "/")
	hc := engineClient()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/sources", nil)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("motor: estado %d", resp.StatusCode)
	}
	var list []engSource
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	srcs := make([]Source, 0, len(list))
	for _, s := range list {
		srcs = append(srcs, &Engine{hc: hc, base: base, id: "sw-" + s.ID, name: s.Name, lang: s.Lang, nsfw: s.NSFW, latest: s.Latest})
	}
	return srcs, nil
}

func (e *Engine) raw() string { return strings.TrimPrefix(e.id, "sw-") }

func (e *Engine) Info() Info {
	return Info{ID: e.id, Name: e.name, Lang: e.lang, Kind: "bridge", BaseURL: e.base, Latest: e.latest, Adult: e.nsfw}
}

func coverRef(u string) string {
	if u == "" {
		return ""
	}
	return "c:" + base64.RawURLEncoding.EncodeToString([]byte("cover\n"+u))
}

func (e *Engine) toManga(m engManga) Manga {
	return Manga{Ref: m.URL, Title: m.Title, Cover: coverRef(m.Thumbnail), Description: m.Description, Author: m.Author,
		Artist: m.Artist, Status: engStatus(m.Status), Genres: m.Genre, Adult: e.nsfw}
}

func engStatus(n int) string {
	switch n {
	case 1:
		return "ongoing"
	case 2, 4:
		return "completed"
	case 3:
		return "licensed"
	case 5:
		return "cancelled"
	case 6:
		return "hiatus"
	}
	return "unknown"
}

func (e *Engine) list(ctx context.Context, typ, query string, page int) (Listing, error) {
	if page < 1 {
		page = 1
	}
	body, _, err := engPost(ctx, e.hc, e.base, "/source/"+e.raw()+"/list", map[string]any{"type": typ, "query": query, "page": page})
	if err != nil {
		return Listing{}, err
	}
	var out struct {
		HasNext bool       `json:"hasNext"`
		Mangas  []engManga `json:"mangas"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Listing{}, err
	}
	l := Listing{HasNext: out.HasNext}
	for _, m := range out.Mangas {
		l.Items = append(l.Items, e.toManga(m))
	}
	return l, nil
}

func (e *Engine) Popular(ctx context.Context, page int) (Listing, error) {
	return e.list(ctx, "popular", "", page)
}
func (e *Engine) Latest(ctx context.Context, page int) (Listing, error) {
	if !e.latest {
		return Listing{}, ErrUnsupported
	}
	return e.list(ctx, "latest", "", page)
}
func (e *Engine) Search(ctx context.Context, q string, page int) (Listing, error) {
	return e.list(ctx, "search", q, page)
}

func (e *Engine) Details(ctx context.Context, ref string) (Manga, error) {
	body, _, err := engPost(ctx, e.hc, e.base, "/source/"+e.raw()+"/manga", map[string]any{"url": ref})
	if err != nil {
		return Manga{}, err
	}
	var m engManga
	if err := json.Unmarshal(body, &m); err != nil {
		return Manga{}, err
	}
	return e.toManga(m), nil
}

func (e *Engine) Chapters(ctx context.Context, ref string, _ []string) ([]Chapter, error) {
	body, _, err := engPost(ctx, e.hc, e.base, "/source/"+e.raw()+"/chapters", map[string]any{"manga": ref})
	if err != nil {
		return nil, err
	}
	var out []struct {
		URL       string  `json:"url"`
		Name      string  `json:"name"`
		Number    float64 `json:"number"`
		Scanlator string  `json:"scanlator"`
		Date      int64   `json:"date"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	chs := make([]Chapter, 0, len(out))
	n := len(out)
	for i, c := range out {
		num := c.Number
		if num < 0 { // sin número: se usa el orden de la fuente (la lista viene de más nuevo a más viejo)
			num = float64(n - i)
		}
		ch := Chapter{Ref: c.URL, Title: c.Name, Number: num, Scanlator: c.Scanlator}
		if c.Date > 0 {
			ch.PublishedAt = c.Date / 1000
		}
		chs = append(chs, ch)
	}
	return chs, nil
}

func (e *Engine) Pages(ctx context.Context, chapterRef string) ([]string, error) {
	body, _, err := engPost(ctx, e.hc, e.base, "/source/"+e.raw()+"/pages", map[string]any{"url": chapterRef})
	if err != nil {
		return nil, err
	}
	var pages []string
	if err := json.Unmarshal(body, &pages); err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("el capítulo no tiene páginas")
	}
	return pages, nil
}

// Image descarga una página (token del motor) o una portada («c:» + token).
func (e *Engine) Image(ctx context.Context, ref string) (*Image, error) {
	ref = strings.TrimPrefix(ref, "c:")
	if ref == "" || len(ref) > 8192 {
		return nil, fmt.Errorf("invalid image ref")
	}
	body, ct, err := engPost(ctx, e.hc, e.base, "/image/"+e.raw(), map[string]any{"ref": ref})
	if err != nil {
		return nil, err
	}
	if ct == "" {
		ct = "image/jpeg"
	}
	return &Image{Body: io.NopCloser(bytes.NewReader(body)), ContentType: ct}, nil
}

// ListEngineExtensions returns the installed packages and the repository catalog.
func ListEngineExtensions(ctx context.Context, base string) ([]SuwayomiExtension, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/extensions", nil)
	if err != nil {
		return nil, err
	}
	resp, err := engineClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("motor: estado %d", resp.StatusCode)
	}
	var extensions []SuwayomiExtension
	err = json.NewDecoder(io.LimitReader(resp.Body, 24<<20)).Decode(&extensions)
	return extensions, err
}

// SetEngineExtension enables an installed package or installs it from the repository.
func SetEngineExtension(ctx context.Context, base, pkg string, enabled bool) error {
	_, _, err := engPost(ctx, engineClient(), strings.TrimRight(base, "/"), "/extensions", map[string]any{
		"pkg": pkg, "enabled": enabled,
	})
	return err
}
