package source

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Local serves manga stored on disk. Layout:
//
//	library/<Series>/<chapter>.cbz|.zip   (or)   library/<Series>/<chapter folder>/001.jpg
//	library/adult/<Series>/...            (series under "adult" or "+18" are marked +18)
//
// A series folder that directly contains images is a single one-shot chapter.
type Local struct {
	root *os.Root
	dir  string
}

func NewLocal(dir string) (*Local, error) {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Local{root: r, dir: dir}, nil
}

func (l *Local) Info() Info {
	return Info{ID: "local", Name: "Biblioteca local", Lang: "multi", Kind: "local", Latest: true}
}

var imgExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".avif": true}

func isImage(name string) bool { return imgExt[strings.ToLower(path.Ext(name))] }
func isArchive(name string) bool {
	e := strings.ToLower(path.Ext(name))
	return e == ".cbz" || e == ".zip"
}

func isAdultDir(name string) bool {
	n := strings.ToLower(name)
	return n == "adult" || n == "+18" || n == "18+" || n == "nsfw"
}

type localSeries struct {
	ref   string // path relative to root
	title string
	adult bool
	mtime int64
}

func (l *Local) series() ([]localSeries, error) {
	var out []localSeries
	var walk func(rel string, adult bool) error
	walk = func(rel string, adult bool) error {
		ents, err := fs.ReadDir(l.root.FS(), orDot(rel))
		if err != nil {
			return err
		}
		for _, e := range ents {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := path.Join(rel, e.Name())
			if rel == "" && isAdultDir(e.Name()) {
				if err := walk(p, true); err != nil {
					return err
				}
				continue
			}
			var mt int64
			if info, err := e.Info(); err == nil {
				mt = info.ModTime().Unix()
			}
			out = append(out, localSeries{ref: p, title: e.Name(), adult: adult, mtime: mt})
		}
		return nil
	}
	if err := walk("", false); err != nil {
		return nil, err
	}
	return out, nil
}

func orDot(s string) string {
	if s == "" {
		return "."
	}
	return s
}

func (l *Local) listing(ctx context.Context, filter func(localSeries) bool, less func(a, b localSeries) bool, page int) (Listing, error) {
	all, err := l.series()
	if err != nil {
		return Listing{}, err
	}
	allowAdult := AdultAllowed(ctx)
	var sel []localSeries
	for _, s := range all {
		if s.adult && !allowAdult {
			continue
		}
		if filter == nil || filter(s) {
			sel = append(sel, s)
		}
	}
	sort.Slice(sel, func(i, j int) bool { return less(sel[i], sel[j]) })
	const size = 48
	if page < 1 {
		page = 1
	}
	start := (page - 1) * size
	var out Listing
	if start < len(sel) {
		end := min(start+size, len(sel))
		for _, s := range sel[start:end] {
			out.Items = append(out.Items, Manga{Ref: s.ref, Title: s.title, Cover: "cover|" + s.ref, Adult: s.adult})
		}
		out.HasNext = end < len(sel)
	}
	return out, nil
}

func byName(a, b localSeries) bool { return naturalLess(a.title, b.title) }

func (l *Local) Popular(ctx context.Context, page int) (Listing, error) {
	return l.listing(ctx, nil, byName, page)
}
func (l *Local) Latest(ctx context.Context, page int) (Listing, error) {
	return l.listing(ctx, nil, func(a, b localSeries) bool { return a.mtime > b.mtime }, page)
}
func (l *Local) Search(ctx context.Context, q string, page int) (Listing, error) {
	q = strings.ToLower(q)
	return l.listing(ctx, func(s localSeries) bool { return strings.Contains(strings.ToLower(s.title), q) }, byName, page)
}

func (l *Local) Details(ctx context.Context, ref string) (Manga, error) {
	if !fs.ValidPath(ref) {
		return Manga{}, fmt.Errorf("invalid ref")
	}
	if _, err := l.root.Stat(ref); err != nil {
		return Manga{}, err
	}
	adult := false
	if first, _, ok := strings.Cut(ref, "/"); ok && isAdultDir(first) {
		adult = true
	}
	return Manga{Ref: ref, Title: path.Base(ref), Cover: "cover|" + ref, Adult: adult, Status: "local"}, nil
}

type localChap struct {
	name string // file or folder name
	dir  bool
}

func (l *Local) chapterEntries(seriesRef string) ([]localChap, bool, error) {
	ents, err := fs.ReadDir(l.root.FS(), seriesRef)
	if err != nil {
		return nil, false, err
	}
	var out []localChap
	images := 0
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		switch {
		case e.IsDir():
			out = append(out, localChap{e.Name(), true})
		case isArchive(e.Name()):
			out = append(out, localChap{e.Name(), false})
		case isImage(e.Name()):
			images++
		}
	}
	return out, images > 0 && len(out) == 0, nil
}

func (l *Local) Chapters(ctx context.Context, ref string, _ []string) ([]Chapter, error) {
	if !fs.ValidPath(ref) {
		return nil, fmt.Errorf("invalid ref")
	}
	ents, oneshot, err := l.chapterEntries(ref)
	if err != nil {
		return nil, err
	}
	if oneshot {
		return []Chapter{{Ref: ref + "|", Title: "Oneshot", Number: 1}}, nil
	}
	sort.Slice(ents, func(i, j int) bool { return naturalLess(ents[i].name, ents[j].name) })
	out := make([]Chapter, 0, len(ents))
	for i, e := range ents {
		title := strings.TrimSuffix(e.name, path.Ext(e.name))
		if e.dir {
			title = e.name
		}
		ch := Chapter{Ref: ref + "|" + e.name, Title: title, Number: chapterNumber(title, i+1)}
		if info, err := fs.Stat(l.root.FS(), path.Join(ref, e.name)); err == nil {
			ch.PublishedAt = info.ModTime().Unix()
		}
		out = append(out, ch)
	}
	return out, nil
}

var numRx = regexp.MustCompile(`\d+(?:\.\d+)?`)
var labelRx = regexp.MustCompile(`(?i)(?:chapter|chap|ch|cap[ií]tulo|cap|c)[\s._-]*(\d+(?:\.\d+)?)`)

// chapterNumber guesses the chapter number from a name, falling back to idx.
func chapterNumber(name string, idx int) float64 {
	if m := labelRx.FindStringSubmatch(name); m != nil {
		f, _ := strconv.ParseFloat(m[1], 64)
		return f
	}
	if all := numRx.FindAllString(name, -1); len(all) > 0 {
		f, _ := strconv.ParseFloat(all[len(all)-1], 64)
		return f
	}
	return float64(idx)
}

// chapter ref: "<series>|<file or folder name>" (empty name = series folder itself)
func splitChapRef(ref string) (series, name string, err error) {
	series, name, ok := strings.Cut(ref, "|")
	if !ok || !fs.ValidPath(series) || (name != "" && !fs.ValidPath(name)) || strings.Contains(name, "/") {
		return "", "", fmt.Errorf("invalid chapter ref")
	}
	return series, name, nil
}

func (l *Local) Pages(ctx context.Context, chapterRef string) ([]string, error) {
	series, name, err := splitChapRef(chapterRef)
	if err != nil {
		return nil, err
	}
	p := series
	if name != "" {
		p = path.Join(series, name)
	}
	if isArchive(name) {
		zr, closeFn, err := l.openZip(p)
		if err != nil {
			return nil, err
		}
		defer closeFn()
		var names []string
		for _, f := range zr.File {
			if !f.FileInfo().IsDir() && isImage(f.Name) && !strings.Contains(f.Name, "__MACOSX") {
				names = append(names, f.Name)
			}
		}
		sort.Slice(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
		refs := make([]string, len(names))
		for i, n := range names {
			refs[i] = "zip|" + p + "|" + n
		}
		return refs, nil
	}
	ents, err := fs.ReadDir(l.root.FS(), p)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && isImage(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
	refs := make([]string, len(names))
	for i, n := range names {
		refs[i] = "file|" + path.Join(p, n)
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("no images found")
	}
	return refs, nil
}

func (l *Local) openZip(rel string) (*zip.Reader, func(), error) {
	f, err := l.root.Open(rel)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	zr, err := zip.NewReader(f, st.Size())
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return zr, func() { f.Close() }, nil
}

func (l *Local) Image(ctx context.Context, ref string) (*Image, error) {
	kind, rest, _ := strings.Cut(ref, "|")
	switch kind {
	case "file":
		if !fs.ValidPath(rest) {
			return nil, fmt.Errorf("invalid ref")
		}
		f, err := l.root.Open(rest)
		if err != nil {
			return nil, err
		}
		return &Image{Body: f, ContentType: mime.TypeByExtension(path.Ext(rest))}, nil
	case "zip":
		arch, entry, ok := strings.Cut(rest, "|")
		if !ok || !fs.ValidPath(arch) {
			return nil, fmt.Errorf("invalid ref")
		}
		zr, closeFn, err := l.openZip(arch)
		if err != nil {
			return nil, err
		}
		defer closeFn()
		for _, f := range zr.File {
			if f.Name == entry {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
				rc.Close()
				if err != nil {
					return nil, err
				}
				return &Image{Body: io.NopCloser(bytes.NewReader(data)), ContentType: mime.TypeByExtension(path.Ext(entry))}, nil
			}
		}
		return nil, fmt.Errorf("entry not found")
	case "cover":
		return l.cover(rest)
	}
	return nil, fmt.Errorf("invalid ref")
}

// cover returns the first page of the first chapter of a series.
func (l *Local) cover(series string) (*Image, error) {
	if !fs.ValidPath(series) {
		return nil, fmt.Errorf("invalid ref")
	}
	chs, err := l.Chapters(context.Background(), series, nil)
	if err != nil || len(chs) == 0 {
		return nil, fmt.Errorf("no chapters")
	}
	pages, err := l.Pages(context.Background(), chs[0].Ref)
	if err != nil || len(pages) == 0 {
		return nil, fmt.Errorf("no pages")
	}
	return l.Image(context.Background(), pages[0])
}

// naturalLess compares strings treating digit runs as numbers (ch2 < ch10).
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if isDigit(a[i]) && isDigit(b[j]) {
			si := i
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			sj := j
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			na, nb := strings.TrimLeft(a[si:i], "0"), strings.TrimLeft(b[sj:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if a[i] != b[j] {
			return a[i] < b[j]
		}
		i++
		j++
	}
	return len(a)-i < len(b)-j
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

var _ = unicode.IsDigit
