package main

import (
	"bytes"
	"cmp"
	"image"
	"image/jpeg"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
)

// Covers for the volumes that begin without one. The browser draws them, from
// a page of the volume; the server says which volumes need one and which
// pages would do.

type Jacket struct {
	ShelfBook
	Bare bool `json:"bare"` // no cover, though most volumes of the series have one
}

func (a *App) jackets(series string) ([]Jacket, error) {
	shelf, err := a.shelves(series)
	if err != nil || len(shelf) == 0 {
		return []Jacket{}, err
	}
	out := make([]Jacket, len(shelf[0].Volumes))
	bare := 0
	thumbs := a.gradeAll(len(out), func(i int) (string, int) { return shelf[0].Volumes[i].Path, coverPage })
	for i, m := range thumbs {
		out[i] = Jacket{shelf[0].Volumes[i], m != nil && colourOf(m) == 0}
		if out[i].Bare {
			bare++
		}
	}
	if bare*2 > len(out) { // their covers have no colours
		for i := range out {
			out[i].Bare = false
		}
	}
	return slices.DeleteFunc(out, func(j Jacket) bool { return !isCBZ(j.Path) }), nil // a CBR cannot be changed
}

// Front is the page a series shows itself with: the first of its first volume.
type Front struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	File  string `json:"file"`
	Etag  string `json:"etag"`
	Cover bool   `json:"cover"` // it looks like a cover
}

func (a *App) fronts() ([]Front, error) {
	rows, err := a.db.Query(`SELECT series, path, mtime, size FROM (
			SELECT *, ROW_NUMBER() OVER (PARTITION BY series ORDER BY ` + coverOrder + `) AS place FROM files)
		WHERE place = 1 ORDER BY series`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Front{}
	for rows.Next() {
		var f Front
		var mtime, size int64
		if err := rows.Scan(&f.Path, &f.File, &mtime, &size); err != nil {
			return nil, err
		}
		if isCBZ(f.File) { // a CBR cannot be changed
			f.Name, f.Etag = filepath.Base(f.Path), makeEtag(mtime, size)
			out = append(out, f)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	doubtful := []int{}
	for i, m := range a.gradeAll(len(out), func(i int) (string, int) { return out[i].File, coverPage }) {
		if m == nil || colourOf(m) == 0 {
			continue
		}
		out[i].Cover = coverShaped(m.Bounds())
		if b := m.Bounds(); max(b.Dy()-b.Dx()*440/300, b.Dx()*440/300-b.Dy()) <= 2 {
			doubtful = append(doubtful, i)
		}
	}
	// These may be cut out of a jacket or of a strip: the whole page tells.
	for k, m := range a.gradeAll(len(doubtful), func(k int) (string, int) { return out[doubtful[k]].File, 0 }) {
		out[doubtful[k]].Cover = m != nil && coverShaped(m.Bounds())
	}
	return out, nil
}

// coverShaped leaves out the strips of the webtoons, most of them cut at 1.6
// times their width, and the banners of who translated. Measured on the first
// pages of 1251 series.
func coverShaped(b image.Rectangle) bool {
	return b.Dy()*100 < b.Dx()*159 && b.Dx()*10 < b.Dy()*26
}

// gradeAll gets many small pictures at once; nil for those that cannot be made.
func (a *App) gradeAll(n int, which func(i int) (p string, page int)) []image.Image {
	out := make([]image.Image, n)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 16)
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			safely(func() error {
				p, page := which(i)
				jpg, err := a.Thumb(p, page)
				if err == nil {
					out[i], _ = jpeg.Decode(bytes.NewReader(jpg))
				}
				return err
			})
		})
	}
	wg.Wait()
	return out
}

// drawings picks the pages with one large drawing, the fullest first.
func (a *App) drawings(p string, pages int) []int {
	const most = 16
	type page struct{ n, panels, ink int }
	var good []page
	for i, m := range a.gradeAll(pages, func(i int) (string, int) { return p, i }) {
		if m == nil || i == 0 || m.Bounds().Dx() > m.Bounds().Dy() {
			continue
		}
		g := greyOf(m)
		if ink := g.ink(); ink >= 15 && ink <= 75 {
			good = append(good, page{i, g.panels(g.Rect, 3), ink})
		}
	}
	slices.SortFunc(good, func(x, y page) int { return cmp.Or(x.panels-y.panels, y.ink-x.ink) })
	out := []int{}
	for _, g := range good[:min(most, len(good))] {
		out = append(out, g.n)
	}
	return out
}

type grey struct{ *image.Gray }

func greyOf(m image.Image) grey {
	b := m.Bounds()
	g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			g.Set(x, y, m.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return grey{g}
}

// ink is how much of the page is not paper, in %.
func (g grey) ink() int {
	n := 0
	for _, v := range g.Pix {
		if v < 170 {
			n++
		}
	}
	return n * 100 / max(1, len(g.Pix))
}

// panels counts the parts that lines across the page, white or black as in the
// past of a story, divide it into.
func (g grey) panels(r image.Rectangle, depth int) int {
	if depth == 0 {
		return 1
	}
	for _, rows := range []bool{true, false} {
		if parts := g.parts(r, rows); len(parts) > 1 {
			n := 0
			for _, p := range parts {
				n += g.panels(p, depth-1)
			}
			return n
		}
	}
	return 1
}

// parts cuts r where whole rows, or columns, are white or black; slivers do not
// count.
func (g grey) parts(r image.Rectangle, rows bool) (out []image.Rectangle) {
	length, across := r.Dy(), r.Dx()
	if !rows {
		length, across = across, length
	}
	from := -1
	for i := range length + 1 {
		empty := i == length
		if !empty {
			dark, black := 0, 0
			for k := range across {
				x, y := r.Min.X+k, r.Min.Y+i
				if !rows {
					x, y = r.Min.X+i, r.Min.Y+k
				}
				if v := g.GrayAt(x, y).Y; v < 40 {
					black++
				} else if v < 215 {
					dark++
				}
			}
			empty = (dark+black)*50 <= across || black*50 >= across*49
		}
		switch {
		case !empty && from < 0:
			from = i
		case empty && from >= 0:
			if i-from >= max(8, length/12) {
				part := image.Rect(r.Min.X, r.Min.Y+from, r.Max.X, r.Min.Y+i)
				if !rows {
					part = image.Rect(r.Min.X+from, r.Min.Y, r.Min.X+i, r.Max.Y)
				}
				out = append(out, part)
			}
			from = -1
		}
	}
	return out
}

func (a *App) jacketRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/jackets", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		return a.jackets(p)
	}))
	api.HandleFunc("GET /api/fronts", reply(func(*http.Request) (any, error) { return a.fronts() }))
	api.HandleFunc("GET /api/drawings", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		s, err := openSource(p)
		if err != nil {
			return nil, err
		}
		n := len(s.pages())
		s.Close()
		return a.drawings(p, n), nil
	}))
}
