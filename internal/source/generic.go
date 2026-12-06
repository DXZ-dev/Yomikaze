package source

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// GenericConfig describes a scraper source in JSON. Selectors use the form
// "css selector@attr1|attr2"; without "@attr" the element text is used.
// URL templates accept {page}, {query} and {ref}. See docs/SOURCES.md.
type GenericConfig struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Lang    string            `json:"lang"`
	BaseURL string            `json:"baseUrl"`
	Adult   bool              `json:"adult"` // whole source is +18
	Headers map[string]string `json:"headers"`
	RateMs  int               `json:"rateMs"`
	Popular *ListCfg          `json:"popular"`
	Latest  *ListCfg          `json:"latest"`
	Search  *ListCfg          `json:"search"`
	Details DetailsCfg        `json:"details"`
	Chaps   ChaptersCfg       `json:"chapters"`
	PagesC  PagesCfg          `json:"pages"`
}

type ListCfg struct {
	URL   string `json:"url"`
	Item  string `json:"item"`
	Title string `json:"title"`
	Link  string `json:"link"`
	Cover string `json:"cover"`
	Next  string `json:"next"` // optional selector; when it exists there is a next page
}

type DetailsCfg struct {
	Title       string `json:"title"`
	Cover       string `json:"cover"`
	Description string `json:"description"`
	Author      string `json:"author"`
	Artist      string `json:"artist"`
	Status      string `json:"status"`
	Genres      string `json:"genres"`
}

type ChaptersCfg struct {
	URL        string `json:"url"` // default: the manga page
	Item       string `json:"item"`
	Title      string `json:"title"`
	Link       string `json:"link"`
	Date       string `json:"date"`
	DateFormat string `json:"dateFormat"` // Go layout, optional
	Number     string `json:"numberRegex"`
}

type PagesCfg struct {
	URL  string `json:"url"` // default: the chapter page
	Item string `json:"item"`
	Attr string `json:"attr"` // e.g. "data-src|src"
}

type Generic struct {
	cfg GenericConfig
	c   *Client
	num *regexp.Regexp
}

func NewGeneric(cfg GenericConfig) (*Generic, error) {
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,40}$`).MatchString(cfg.ID) {
		return nil, fmt.Errorf("id must match [a-z0-9_-]{2,41}")
	}
	if cfg.ID == "local" || cfg.ID == "mangadex" {
		return nil, fmt.Errorf("id %q is reserved", cfg.ID)
	}
	if u, err := url.Parse(cfg.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("baseUrl must be an http(s) URL")
	}
	if cfg.Name == "" {
		cfg.Name = cfg.ID
	}
	if cfg.Lang == "" {
		cfg.Lang = "multi"
	}
	if cfg.Chaps.Item == "" || cfg.PagesC.Item == "" {
		return nil, fmt.Errorf("chapters.item and pages.item are required")
	}
	rate := cfg.RateMs
	if rate <= 0 {
		rate = 500
	}
	re := cfg.Chaps.Number
	if re == "" {
		re = `(\d+(?:\.\d+)?)`
	}
	rx, err := regexp.Compile(re)
	if err != nil {
		return nil, fmt.Errorf("numberRegex: %w", err)
	}
	h := map[string]string{"Referer": strings.TrimRight(cfg.BaseURL, "/") + "/"}
	for k, v := range cfg.Headers {
		h[k] = v
	}
	return &Generic{cfg: cfg, c: NewClient(time.Duration(rate)*time.Millisecond, h), num: rx}, nil
}

func (g *Generic) Info() Info {
	return Info{ID: g.cfg.ID, Name: g.cfg.Name, Lang: g.cfg.Lang, Kind: "scraper",
		BaseURL: g.cfg.BaseURL, Latest: g.cfg.Latest != nil, Adult: g.cfg.Adult}
}

func (g *Generic) abs(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

func (g *Generic) fetchDoc(ctx context.Context, u string) (*goquery.Document, error) {
	resp, err := g.c.Get(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return goquery.NewDocumentFromReader(io.LimitReader(resp.Body, 16<<20))
}

// pickSel evaluates "css@attr1|attr2" inside s.
func pickSel(s *goquery.Selection, spec string) string {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return ""
	}
	css, attrs := spec, ""
	if i := strings.LastIndex(spec, "@"); i >= 0 {
		css, attrs = strings.TrimSpace(spec[:i]), spec[i+1:]
	}
	sel := s
	if css != "" && css != "." {
		sel = s.Find(css)
	}
	sel = sel.First()
	if sel.Length() == 0 {
		return ""
	}
	if attrs == "" {
		return strings.TrimSpace(sel.Text())
	}
	for _, a := range strings.Split(attrs, "|") {
		if v, ok := sel.Attr(strings.TrimSpace(a)); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func expand(tpl string, page int, query, ref string) string {
	r := strings.NewReplacer("{page}", strconv.Itoa(page), "{query}", url.QueryEscape(query), "{ref}", ref)
	return r.Replace(tpl)
}

func (g *Generic) list(ctx context.Context, lc *ListCfg, page int, query string) (Listing, error) {
	if lc == nil || lc.URL == "" {
		return Listing{}, ErrUnsupported
	}
	if page < 1 {
		page = 1
	}
	u := g.abs(g.cfg.BaseURL, expand(lc.URL, page, query, ""))
	doc, err := g.fetchDoc(ctx, u)
	if err != nil {
		return Listing{}, err
	}
	var out Listing
	doc.Find(lc.Item).Each(func(_ int, s *goquery.Selection) {
		link := pickSel(s, lc.Link)
		title := pickSel(s, lc.Title)
		if link == "" || title == "" {
			return
		}
		m := Manga{Ref: g.abs(u, link), Title: title, Adult: g.cfg.Adult}
		if c := pickSel(s, lc.Cover); c != "" {
			m.Cover = g.abs(u, c)
		}
		out.Items = append(out.Items, m)
	})
	if lc.Next != "" {
		out.HasNext = doc.Find(strings.SplitN(lc.Next, "@", 2)[0]).Length() > 0
	} else {
		out.HasNext = len(out.Items) > 0
	}
	return out, nil
}

func (g *Generic) Popular(ctx context.Context, page int) (Listing, error) {
	return g.list(ctx, g.cfg.Popular, page, "")
}
func (g *Generic) Latest(ctx context.Context, page int) (Listing, error) {
	return g.list(ctx, g.cfg.Latest, page, "")
}
func (g *Generic) Search(ctx context.Context, q string, page int) (Listing, error) {
	return g.list(ctx, g.cfg.Search, page, q)
}

func (g *Generic) Details(ctx context.Context, ref string) (Manga, error) {
	doc, err := g.fetchDoc(ctx, ref)
	if err != nil {
		return Manga{}, err
	}
	d := g.cfg.Details
	root := doc.Selection
	m := Manga{
		Ref:         ref,
		Title:       pickSel(root, d.Title),
		Description: pickSel(root, d.Description),
		Author:      pickSel(root, d.Author),
		Artist:      pickSel(root, d.Artist),
		Status:      strings.ToLower(pickSel(root, d.Status)),
		Adult:       g.cfg.Adult,
	}
	if c := pickSel(root, d.Cover); c != "" {
		m.Cover = g.abs(ref, c)
	}
	if d.Genres != "" {
		css := strings.SplitN(d.Genres, "@", 2)[0]
		root.Find(css).Each(func(_ int, s *goquery.Selection) {
			if t := strings.TrimSpace(s.Text()); t != "" {
				m.Genres = append(m.Genres, t)
			}
		})
	}
	if m.Title == "" {
		return Manga{}, fmt.Errorf("could not read title (check details.title selector)")
	}
	return m, nil
}

var dateLayouts = []string{time.RFC3339, "2006-01-02", "2006-01-02 15:04:05", "02/01/2006", "01/02/2006", "January 2, 2006", "Jan 2, 2006", "2 January 2006"}

func parseDate(s, layout string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	ls := dateLayouts
	if layout != "" {
		ls = append([]string{layout}, ls...)
	}
	for _, l := range ls {
		if t, err := time.Parse(l, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func (g *Generic) Chapters(ctx context.Context, ref string, _ []string) ([]Chapter, error) {
	u := ref
	if g.cfg.Chaps.URL != "" {
		u = g.abs(g.cfg.BaseURL, expand(g.cfg.Chaps.URL, 1, "", ref))
	}
	doc, err := g.fetchDoc(ctx, u)
	if err != nil {
		return nil, err
	}
	cc := g.cfg.Chaps
	var out []Chapter
	seen := map[string]bool{}
	doc.Find(cc.Item).Each(func(_ int, s *goquery.Selection) {
		link := pickSel(s, cc.Link)
		if link == "" {
			return
		}
		full := g.abs(u, link)
		if seen[full] {
			return
		}
		seen[full] = true
		title := pickSel(s, cc.Title)
		ch := Chapter{Ref: full, Title: title, Lang: g.cfg.Lang, PublishedAt: parseDate(pickSel(s, cc.Date), cc.DateFormat)}
		if ch.Lang == "multi" {
			ch.Lang = ""
		}
		if all := g.num.FindAllStringSubmatch(title+" "+full, -1); len(all) > 0 {
			// prefer a number in the title, otherwise one in the URL
			if t := g.num.FindStringSubmatch(title); t != nil {
				ch.Number, _ = strconv.ParseFloat(t[len(t)-1], 64)
			} else {
				last := all[len(all)-1]
				ch.Number, _ = strconv.ParseFloat(last[len(last)-1], 64)
			}
		}
		out = append(out, ch)
	})
	// Sites list newest first; keep numbering sane even when no number matched.
	if len(out) > 0 {
		allZero := true
		for _, c := range out {
			if c.Number != 0 {
				allZero = false
				break
			}
		}
		if allZero {
			for i := range out {
				out[i].Number = float64(len(out) - i)
			}
		}
	}
	return out, nil
}

func (g *Generic) Pages(ctx context.Context, chapterRef string) ([]string, error) {
	u := chapterRef
	if g.cfg.PagesC.URL != "" {
		u = g.abs(g.cfg.BaseURL, expand(g.cfg.PagesC.URL, 1, "", chapterRef))
	}
	doc, err := g.fetchDoc(ctx, u)
	if err != nil {
		return nil, err
	}
	attr := g.cfg.PagesC.Attr
	if attr == "" {
		attr = "data-src|data-lazy-src|src"
	}
	var refs []string
	doc.Find(g.cfg.PagesC.Item).Each(func(_ int, s *goquery.Selection) {
		for _, a := range strings.Split(attr, "|") {
			if v, ok := s.Attr(strings.TrimSpace(a)); ok && strings.TrimSpace(v) != "" && !strings.HasPrefix(strings.TrimSpace(v), "data:") {
				refs = append(refs, g.abs(u, v))
				return
			}
		}
	})
	if len(refs) == 0 {
		return nil, fmt.Errorf("no pages found (check pages.item / pages.attr)")
	}
	return refs, nil
}

func (g *Generic) Image(ctx context.Context, ref string) (*Image, error) {
	resp, err := g.c.Get(ctx, ref, nil)
	if err != nil {
		return nil, err
	}
	return &Image{Body: resp.Body, ContentType: resp.Header.Get("Content-Type")}, nil
}
