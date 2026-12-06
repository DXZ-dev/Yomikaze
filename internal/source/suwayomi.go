package source

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Suwayomi bridges an existing Suwayomi-Server: each of its installed sources
// (Tachiyomi/Mihon extensions) appears in Mangaku as an ordinary source.
type Suwayomi struct {
	c                   *Client
	base                string
	id, name, lang      string
	nsfw, supportLatest bool
}

type swSource struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Lang           string `json:"lang"`
	IsNsfw         bool   `json:"isNsfw"`
	SupportsLatest bool   `json:"supportsLatest"`
}

func newSWClient(auth string) *Client {
	h := map[string]string{}
	if auth != "" {
		h["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(auth))
	}
	c := NewClient(0, h)
	c.hc.Timeout = 120 * time.Second // extensions can be slow to scrape
	return c
}

func swGQL(ctx context.Context, c *Client, base, query string, vars map[string]any, out any) error {
	var res struct {
		Data   any `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	res.Data = out
	if err := c.PostJSON(ctx, base+"/api/graphql", map[string]any{"query": query, "variables": vars}, &res); err != nil {
		return err
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("suwayomi: %s", res.Errors[0].Message)
	}
	return nil
}

// DiscoverSuwayomi lists the sources of a Suwayomi server as Mangaku sources.
func DiscoverSuwayomi(ctx context.Context, baseURL, auth string) ([]Source, error) {
	base := strings.TrimRight(baseURL, "/")
	c := newSWClient(auth)
	var out struct {
		Sources struct {
			Nodes []swSource `json:"nodes"`
		} `json:"sources"`
	}
	if err := swGQL(ctx, c, base, `{ sources { nodes { id name lang isNsfw supportsLatest } } }`, nil, &out); err != nil {
		return nil, err
	}
	var srcs []Source
	for _, s := range out.Sources.Nodes {
		if s.ID == "0" || s.Lang == "localsourcelang" { // Suwayomi's own local folder
			continue
		}
		srcs = append(srcs, &Suwayomi{c: c, base: base, id: "sw-" + s.ID, name: s.Name, lang: s.Lang, nsfw: s.IsNsfw, supportLatest: s.SupportsLatest})
	}
	return srcs, nil
}

func (s *Suwayomi) rawID() string { return strings.TrimPrefix(s.id, "sw-") }

func (s *Suwayomi) Info() Info {
	return Info{ID: s.id, Name: s.name, Lang: s.lang, Kind: "bridge", BaseURL: s.base, Latest: s.supportLatest, Adult: s.nsfw}
}

type swManga struct {
	ID           int      `json:"id"`
	Title        string   `json:"title"`
	ThumbnailURL string   `json:"thumbnailUrl"`
	Description  string   `json:"description"`
	Author       string   `json:"author"`
	Artist       string   `json:"artist"`
	Status       string   `json:"status"`
	Genre        []string `json:"genre"`
}

const swMangaFields = `id title thumbnailUrl description author artist status genre`

func (s *Suwayomi) toManga(m swManga) Manga {
	return Manga{Ref: strconv.Itoa(m.ID), Title: m.Title, Cover: m.ThumbnailURL, Description: m.Description,
		Author: m.Author, Artist: m.Artist, Status: strings.ToLower(m.Status), Genres: m.Genre, Adult: s.nsfw}
}

func (s *Suwayomi) list(ctx context.Context, typ, query string, page int) (Listing, error) {
	if page < 1 {
		page = 1
	}
	in := map[string]any{"source": s.rawID(), "type": typ, "page": page}
	if typ == "SEARCH" {
		in["query"] = query
	}
	var out struct {
		R struct {
			HasNext bool      `json:"hasNextPage"`
			Mangas  []swManga `json:"mangas"`
		} `json:"fetchSourceManga"`
	}
	err := swGQL(ctx, s.c, s.base, `mutation($i: FetchSourceMangaInput!){ fetchSourceManga(input:$i){ hasNextPage mangas{ `+swMangaFields+` } } }`,
		map[string]any{"i": in}, &out)
	if err != nil {
		return Listing{}, err
	}
	l := Listing{HasNext: out.R.HasNext}
	for _, m := range out.R.Mangas {
		l.Items = append(l.Items, s.toManga(m))
	}
	return l, nil
}

func (s *Suwayomi) Popular(ctx context.Context, page int) (Listing, error) {
	return s.list(ctx, "POPULAR", "", page)
}
func (s *Suwayomi) Latest(ctx context.Context, page int) (Listing, error) {
	if !s.supportLatest {
		return Listing{}, ErrUnsupported
	}
	return s.list(ctx, "LATEST", "", page)
}
func (s *Suwayomi) Search(ctx context.Context, q string, page int) (Listing, error) {
	return s.list(ctx, "SEARCH", q, page)
}

func (s *Suwayomi) Details(ctx context.Context, ref string) (Manga, error) {
	id, err := strconv.Atoi(ref)
	if err != nil {
		return Manga{}, fmt.Errorf("invalid ref")
	}
	var out struct {
		R struct {
			Manga swManga `json:"manga"`
		} `json:"fetchManga"`
	}
	err = swGQL(ctx, s.c, s.base, `mutation($i: FetchMangaInput!){ fetchManga(input:$i){ manga{ `+swMangaFields+` } } }`,
		map[string]any{"i": map[string]any{"id": id}}, &out)
	if err != nil {
		return Manga{}, err
	}
	return s.toManga(out.R.Manga), nil
}

func (s *Suwayomi) Chapters(ctx context.Context, ref string, _ []string) ([]Chapter, error) {
	id, err := strconv.Atoi(ref)
	if err != nil {
		return nil, fmt.Errorf("invalid ref")
	}
	var out struct {
		R struct {
			Chapters []struct {
				ID            int     `json:"id"`
				Name          string  `json:"name"`
				ChapterNumber float64 `json:"chapterNumber"`
				Scanlator     *string `json:"scanlator"`
				UploadDate    string  `json:"uploadDate"`
				SourceOrder   int     `json:"sourceOrder"`
			} `json:"chapters"`
		} `json:"fetchChapters"`
	}
	err = swGQL(ctx, s.c, s.base, `mutation($i: FetchChaptersInput!){ fetchChapters(input:$i){ chapters{ id name chapterNumber scanlator uploadDate sourceOrder } } }`,
		map[string]any{"i": map[string]any{"mangaId": id}}, &out)
	if err != nil {
		return nil, err
	}
	n := len(out.R.Chapters)
	chs := make([]Chapter, 0, n)
	for _, c := range out.R.Chapters {
		num := c.ChapterNumber
		if num < 0 { // unknown number: fall back to the source's own order
			num = float64(c.SourceOrder)
		}
		ch := Chapter{Ref: strconv.Itoa(c.ID), Title: c.Name, Number: num} // Lang "": language is chosen by picking the source
		if c.Scanlator != nil {
			ch.Scanlator = *c.Scanlator
		}
		if ms, err := strconv.ParseInt(c.UploadDate, 10, 64); err == nil && ms > 0 {
			ch.PublishedAt = ms / 1000
		}
		chs = append(chs, ch)
	}
	return chs, nil
}

func (s *Suwayomi) Pages(ctx context.Context, chapterRef string) ([]string, error) {
	id, err := strconv.Atoi(chapterRef)
	if err != nil {
		return nil, fmt.Errorf("invalid ref")
	}
	var out struct {
		R struct {
			Pages []string `json:"pages"`
		} `json:"fetchChapterPages"`
	}
	err = swGQL(ctx, s.c, s.base, `mutation($i: FetchChapterPagesInput!){ fetchChapterPages(input:$i){ pages } }`,
		map[string]any{"i": map[string]any{"chapterId": id}}, &out)
	if err != nil {
		return nil, err
	}
	if len(out.R.Pages) == 0 {
		return nil, fmt.Errorf("el capítulo no tiene páginas")
	}
	return out.R.Pages, nil
}

// Image fetches a page or thumbnail. Only Suwayomi's own /api/ paths are allowed.
func (s *Suwayomi) Image(ctx context.Context, ref string) (*Image, error) {
	if !strings.HasPrefix(ref, "/api/") || strings.Contains(ref, "..") {
		return nil, fmt.Errorf("invalid image ref")
	}
	resp, err := s.c.Get(ctx, s.base+ref, nil)
	if err != nil {
		return nil, err
	}
	return &Image{Body: resp.Body, ContentType: resp.Header.Get("Content-Type")}, nil
}

type SuwayomiExtension struct {
	Package   string `json:"pkgName"`
	Name      string `json:"name"`
	Version   string `json:"versionName"`
	Lang      string `json:"lang"`
	Installed bool   `json:"isInstalled"`
	Sources   struct {
		Nodes []swSource `json:"nodes"`
	} `json:"source"`
}

func ListSuwayomiExtensions(ctx context.Context, baseURL, auth string) ([]SuwayomiExtension, error) {
	var out struct {
		Extensions struct {
			Nodes []SuwayomiExtension `json:"nodes"`
		} `json:"extensions"`
	}
	query := `{extensions{nodes{pkgName name versionName lang isInstalled source{nodes{id name lang isNsfw}}}}}`
	err := swGQL(ctx, newSWClient(auth), strings.TrimRight(baseURL, "/"), query, nil, &out)
	return out.Extensions.Nodes, err
}

func SetSuwayomiExtension(ctx context.Context, baseURL, auth, pkg string, install bool) error {
	action := "uninstall"
	if install {
		action = "install"
	}
	query := `mutation($id:String!,$patch:UpdateExtensionPatchInput!){updateExtension(input:{id:$id,patch:$patch}){__typename}}`
	vars := map[string]any{"id": pkg, "patch": map[string]bool{action: true}}
	var out map[string]any
	return swGQL(ctx, newSWClient(auth), strings.TrimRight(baseURL, "/"), query, vars, &out)
}
