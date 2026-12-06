package source

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const mdAPI = "https://api.mangadex.org"

// MangaDex uses the official public API (https://api.mangadex.org/docs/).
type MangaDex struct {
	api *Client // rate limited (API allows ~5 req/s)
	img *Client // image servers, no artificial gap
}

func NewMangaDex() *MangaDex {
	return &MangaDex{
		api: NewClient(250*time.Millisecond, nil),
		img: NewClient(0, nil),
	}
}

func (m *MangaDex) Info() Info {
	return Info{ID: "mangadex", Name: "MangaDex", Lang: "multi", Kind: "api", BaseURL: "https://mangadex.org", Latest: true}
}

type mdRel struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Attributes struct {
		FileName string `json:"fileName"`
		Name     string `json:"name"`
	} `json:"attributes"`
}

type mdManga struct {
	ID         string `json:"id"`
	Attributes struct {
		Title         map[string]string   `json:"title"`
		AltTitles     []map[string]string `json:"altTitles"`
		Description   map[string]string   `json:"description"`
		Status        string              `json:"status"`
		ContentRating string              `json:"contentRating"`
		Tags          []struct {
			Attributes struct {
				Name map[string]string `json:"name"`
			} `json:"attributes"`
		} `json:"tags"`
	} `json:"attributes"`
	Relationships []mdRel `json:"relationships"`
}

func pick(m map[string]string, prefs ...string) string {
	for _, p := range prefs {
		if v := strings.TrimSpace(m[p]); v != "" {
			return v
		}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	return ""
}

func (x mdManga) toManga() Manga {
	a := x.Attributes
	title := pick(a.Title, "en", "es", "ja-ro")
	if title == "" {
		for _, alt := range a.AltTitles {
			if t := pick(alt, "en", "es"); t != "" {
				title = t
				break
			}
		}
	}
	out := Manga{
		Ref:         x.ID,
		Title:       title,
		Description: pick(a.Description, "en", "es"),
		Status:      a.Status,
		Adult:       a.ContentRating == "erotica" || a.ContentRating == "pornographic",
	}
	for _, t := range a.Tags {
		if n := pick(t.Attributes.Name, "en"); n != "" {
			out.Genres = append(out.Genres, n)
		}
	}
	for _, r := range x.Relationships {
		switch r.Type {
		case "cover_art":
			if r.Attributes.FileName != "" {
				out.Cover = fmt.Sprintf("https://uploads.mangadex.org/covers/%s/%s.512.jpg", x.ID, r.Attributes.FileName)
			}
		case "author":
			if out.Author == "" {
				out.Author = r.Attributes.Name
			}
		case "artist":
			if out.Artist == "" {
				out.Artist = r.Attributes.Name
			}
		}
	}
	return out
}

const pageSize = 24

func (m *MangaDex) ratings(ctx context.Context, all bool) []string {
	if all || AdultAllowed(ctx) {
		return []string{"safe", "suggestive", "erotica", "pornographic"}
	}
	return []string{"safe", "suggestive"}
}

func (m *MangaDex) list(ctx context.Context, q url.Values, page int) (Listing, error) {
	if page < 1 {
		page = 1
	}
	q.Set("limit", strconv.Itoa(pageSize))
	q.Set("offset", strconv.Itoa((page-1)*pageSize))
	q.Add("includes[]", "cover_art")
	for _, r := range m.ratings(ctx, false) {
		q.Add("contentRating[]", r)
	}
	for _, l := range LangsFrom(ctx) {
		q.Add("availableTranslatedLanguage[]", l)
	}
	var res struct {
		Data  []mdManga `json:"data"`
		Total int       `json:"total"`
	}
	if err := m.api.GetJSON(ctx, mdAPI+"/manga?"+q.Encode(), &res); err != nil {
		return Listing{}, err
	}
	out := Listing{HasNext: page*pageSize < res.Total && page*pageSize < 10000}
	for _, d := range res.Data {
		out.Items = append(out.Items, d.toManga())
	}
	return out, nil
}

func (m *MangaDex) Popular(ctx context.Context, page int) (Listing, error) {
	q := url.Values{}
	q.Set("order[followedCount]", "desc")
	q.Add("hasAvailableChapters", "true")
	return m.list(ctx, q, page)
}

func (m *MangaDex) Latest(ctx context.Context, page int) (Listing, error) {
	q := url.Values{}
	q.Set("order[latestUploadedChapter]", "desc")
	q.Add("hasAvailableChapters", "true")
	return m.list(ctx, q, page)
}

func (m *MangaDex) Search(ctx context.Context, query string, page int) (Listing, error) {
	q := url.Values{}
	q.Set("title", query)
	q.Set("order[relevance]", "desc")
	return m.list(ctx, q, page)
}

func (m *MangaDex) Details(ctx context.Context, ref string) (Manga, error) {
	q := url.Values{}
	q.Add("includes[]", "cover_art")
	q.Add("includes[]", "author")
	q.Add("includes[]", "artist")
	var res struct {
		Data mdManga `json:"data"`
	}
	if err := m.api.GetJSON(ctx, mdAPI+"/manga/"+url.PathEscape(ref)+"?"+q.Encode(), &res); err != nil {
		return Manga{}, err
	}
	return res.Data.toManga(), nil
}

type mdChapter struct {
	ID         string `json:"id"`
	Attributes struct {
		Volume             *string `json:"volume"`
		Chapter            *string `json:"chapter"`
		Title              *string `json:"title"`
		TranslatedLanguage string  `json:"translatedLanguage"`
		PublishAt          string  `json:"publishAt"`
		Pages              int     `json:"pages"`
		ExternalURL        *string `json:"externalUrl"`
	} `json:"attributes"`
	Relationships []mdRel `json:"relationships"`
}

func (m *MangaDex) Chapters(ctx context.Context, ref string, langs []string) ([]Chapter, error) {
	best := map[string]Chapter{} // dedupe scanlation groups: lang|number
	var order []string
	for offset := 0; ; {
		q := url.Values{}
		q.Set("limit", "500")
		q.Set("offset", strconv.Itoa(offset))
		q.Set("order[chapter]", "asc")
		q.Set("includeExternalUrl", "0")
		q.Add("includes[]", "scanlation_group")
		for _, l := range langs {
			q.Add("translatedLanguage[]", l)
		}
		for _, r := range m.ratings(ctx, true) {
			q.Add("contentRating[]", r)
		}
		var res struct {
			Data  []mdChapter `json:"data"`
			Total int         `json:"total"`
		}
		if err := m.api.GetJSON(ctx, mdAPI+"/manga/"+url.PathEscape(ref)+"/feed?"+q.Encode(), &res); err != nil {
			return nil, err
		}
		for _, c := range res.Data {
			a := c.Attributes
			if a.Pages == 0 || (a.ExternalURL != nil && *a.ExternalURL != "") {
				continue // external chapters cannot be read here
			}
			ch := Chapter{Ref: c.ID, Lang: a.TranslatedLanguage, PageCount: a.Pages}
			if a.Title != nil {
				ch.Title = strings.TrimSpace(*a.Title)
			}
			if a.Volume != nil {
				ch.Volume = *a.Volume
			}
			numStr := ""
			if a.Chapter != nil {
				numStr = *a.Chapter
				ch.Number, _ = strconv.ParseFloat(numStr, 64)
			}
			if t, err := time.Parse(time.RFC3339, a.PublishAt); err == nil {
				ch.PublishedAt = t.Unix()
			}
			for _, r := range c.Relationships {
				if r.Type == "scanlation_group" && ch.Scanlator == "" {
					ch.Scanlator = r.Attributes.Name
				}
			}
			key := ch.Lang + "|" + numStr
			if numStr == "" {
				key += "|" + c.ID // oneshots/specials are all kept
			}
			prev, ok := best[key]
			if !ok {
				order = append(order, key)
			}
			if !ok || ch.PageCount > prev.PageCount || (ch.PageCount == prev.PageCount && ch.PublishedAt < prev.PublishedAt) {
				best[key] = ch
			}
		}
		offset += len(res.Data)
		if len(res.Data) == 0 || offset >= res.Total || offset >= 10000 {
			break
		}
	}
	out := make([]Chapter, 0, len(order))
	for _, k := range order {
		out = append(out, best[k])
	}
	return out, nil
}

func (m *MangaDex) Pages(ctx context.Context, chapterRef string) ([]string, error) {
	var res struct {
		BaseURL string `json:"baseUrl"`
		Chapter struct {
			Hash string   `json:"hash"`
			Data []string `json:"data"`
		} `json:"chapter"`
	}
	if err := m.api.GetJSON(ctx, mdAPI+"/at-home/server/"+url.PathEscape(chapterRef), &res); err != nil {
		return nil, err
	}
	if len(res.Chapter.Data) == 0 {
		return nil, fmt.Errorf("chapter has no pages")
	}
	refs := make([]string, len(res.Chapter.Data))
	for i, f := range res.Chapter.Data {
		refs[i] = res.BaseURL + "/data/" + res.Chapter.Hash + "/" + f
	}
	return refs, nil
}

func (m *MangaDex) Image(ctx context.Context, ref string) (*Image, error) {
	resp, err := m.img.Get(ctx, ref, nil)
	if err != nil {
		return nil, err
	}
	return &Image{Body: resp.Body, ContentType: resp.Header.Get("Content-Type")}, nil
}
