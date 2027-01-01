package main

import (
	"encoding/json"
	"image"
	"math"
	"net/http"
	"path/filepath"
	"slices"

	"golang.org/x/image/draw"
)

// Recipe is a chain of steps for every page of many archives, done in the order
// of the fields.
type Recipe struct {
	Name   string `json:"name,omitempty"`
	First  int    `json:"first,omitempty"`  // pages dropped from the start
	Last   int    `json:"last,omitempty"`   // and from the end
	Crop   int    `json:"crop,omitempty"`   // blank borders go, at most this part of the page (%) from each side
	Black  int    `json:"black,omitempty"`  // how far the ink goes towards black, %
	Yellow bool   `json:"yellow,omitempty"` // the paper becomes white
	Split  bool   `json:"split,omitempty"`  // double pages become two
	Width  int    `json:"width,omitempty"`  // wider pages are reduced to this
}

func (r Recipe) check() error {
	if r.First < 0 || r.Last < 0 || r.Crop < 0 || r.Crop > 30 || r.Black < 0 || r.Black > 100 || r.Width != 0 && (r.Width < 300 || r.Width > 10000) ||
		r == (Recipe{Name: r.Name}) {
		return userError("badrequest")
	}
	return nil
}

// Cooked is what became of a page. The pieces are nil when it stays as it is.
type Cooked struct {
	Pieces   []image.Image
	Cropped  bool // a border was cut
	Coloured bool // so its tones were left alone
}

// cook applies the recipe to one page. rtl: the right half of a double page
// comes first.
func (r Recipe) cook(src image.Image, rtl bool) (c Cooked) {
	b := src.Bounds()
	m := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(m, m.Rect, image.White, image.Point{}, draw.Src) // transparent paper is white
	draw.Draw(m, m.Rect, src, b.Min, draw.Over)
	changed := false
	if r.Crop > 0 {
		if in := inner(m, r.Crop); in != m.Rect {
			m, changed, c.Cropped = m.SubImage(in).(*image.RGBA), true, true
		}
	}
	if r.Black > 0 || r.Yellow {
		ink, paper, coloured := tones(m)
		if c.Coloured = coloured; !coloured && r.retone(m, ink, paper) {
			changed = true
		}
	}
	halves := []image.Rectangle{m.Bounds()}
	if w, h := m.Bounds().Dx(), m.Bounds().Dy(); r.Split && w > h {
		middle := m.Bounds().Min.X + w/2
		left, right := m.Bounds(), m.Bounds()
		left.Max.X, right.Min.X = middle, middle
		halves = []image.Rectangle{left, right}
		if rtl {
			slices.Reverse(halves)
		}
		changed = true
	}
	for _, half := range halves {
		var piece image.Image = m.SubImage(half)
		if w := half.Dx(); r.Width > 0 && w > r.Width {
			small := image.NewRGBA(image.Rect(0, 0, r.Width, max(1, half.Dy()*r.Width/w)))
			draw.CatmullRom.Scale(small, small.Rect, piece, half, draw.Src, nil)
			piece, changed = small, true
		}
		c.Pieces = append(c.Pieces, piece)
	}
	if !changed {
		c.Pieces = nil
	}
	return c
}

// inner finds the page inside its blank borders. A line is blank while almost
// all of it has the colour of the outermost one, so that it stops at the
// first drawing, balloon or page number; most is a part of the page, in %.
// ponytail: every page on its own, so sizes vary a little within a file; one
// cut for all would take a pass more
func inner(m *image.RGBA, most int) image.Rectangle {
	b := m.Rect
	// blank looks at line i counted from a side: 0 top, 1 bottom, 2 left, 3 right.
	pixel := func(side, i, k int) []uint8 {
		x, y := k, i
		switch side {
		case 1:
			y = b.Dy() - 1 - i
		case 2:
			x, y = i, k
		case 3:
			x, y = b.Dx()-1-i, k
		}
		return m.Pix[m.PixOffset(b.Min.X+x, b.Min.Y+y):][:3]
	}
	cut := [4]int{}
	for side := range cut {
		length, depth := b.Dx(), b.Dy()
		if side > 1 {
			length, depth = depth, length
		}
		var usual [3]int // the median of the outermost line
		for ch := range usual {
			var count [256]int
			for k := range length {
				count[pixel(side, 0, k)[ch]]++
			}
			usual[ch] = percentile(count[:], length, 0.5)
		}
		limit := depth * most / 100
		n := 0
		for ; n < limit; n++ {
			other := 0
			for k := range length {
				p := pixel(side, n, k)
				if abs(int(p[0])-usual[0]) > 30 || abs(int(p[1])-usual[1]) > 30 || abs(int(p[2])-usual[2]) > 30 {
					other++
				}
			}
			if other*250 > length { // 0.4%: dust, not a line
				break
			}
		}
		if n*200 > depth { // less than half a percent is not worth a cut
			cut[side] = max(0, n-depth/200) // and a little air stays
		}
	}
	out := image.Rect(b.Min.X+cut[2], b.Min.Y+cut[0], b.Max.X-cut[3], b.Max.Y-cut[1])
	if out.Dx()*2 < b.Dx() || out.Dy()*2 < b.Dy() {
		return b
	}
	return out
}

func abs(n int) int { return max(n, -n) }

// percentile is the value below which a part of the counted ones lies.
func percentile(count []int, total int, part float64) int {
	sum := 0
	for v, n := range count {
		if sum += n; float64(sum) >= part*float64(total) {
			return v
		}
	}
	return len(count) - 1
}

// tones finds the colour of the ink and that of the paper, and whether the page
// has colours of its own. Yellowed paper is no colour: it is judged after the
// tint of the paper has been taken away.
func tones(m *image.RGBA) (ink, paper [3]int, coloured bool) {
	b := m.Bounds()
	step := max(1, min(b.Dx(), b.Dy())/300)
	total := 0
	var count [3][256]int
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			p := m.Pix[m.PixOffset(x, y):]
			for ch := range count {
				count[ch][p[ch]]++
			}
			total++
		}
	}
	for ch := range count {
		ink[ch], paper[ch] = percentile(count[ch][:], total, 0.01), percentile(count[ch][:], total, 0.98)-6
	}
	lo, hi := min(paper[0], paper[1], paper[2]), max(paper[0], paper[1], paper[2])
	if hi < 165 || hi-lo > 90 || paper[1] > paper[0]+12 || paper[2] > paper[1]+12 {
		return ink, paper, true // no paper looks like this, however old
	}
	if min(paper[0]-ink[0], paper[1]-ink[1], paper[2]-ink[2]) < 60 {
		ink = [3]int{} // hardly any ink: nothing to judge its black by
	}
	tinted := 0
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			p := m.Pix[m.PixOffset(x, y):]
			lo, hi := 255, 0
			for ch := range 3 {
				v := max(0, min((int(p[ch])-ink[ch])*255/(paper[ch]-ink[ch]), 255))
				lo, hi = min(lo, v), max(hi, v)
			}
			if hi-lo > 48 {
				tinted++
			}
		}
	}
	return ink, paper, tinted*25 > total
}

// retone stretches the tones between ink and paper; false when they are fine.
func (r Recipe) retone(m *image.RGBA, ink, paper [3]int) bool {
	var curve [3][256]uint8
	some := false
	darkest := min(ink[0], ink[1], ink[2])
	for ch := range curve {
		low, high := 0.0, 255.0
		if r.Black > 0 {
			from := float64(darkest) // one for all: the tint is not this step's business
			if r.Yellow {
				from = float64(ink[ch])
			}
			low = from * float64(r.Black) / 100
		}
		if r.Yellow {
			high = float64(paper[ch])
		}
		some = some || low > 4 || high < 244 // white is taken a little below 255
		for v := range 256 {
			curve[ch][v] = uint8(math.Round(max(0, min((float64(v)-low)*255/(high-low), 255))))
		}
	}
	if !some {
		return false
	}
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := m.Pix[m.PixOffset(b.Min.X, y):][:b.Dx()*4]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2] = curve[0][row[i]], curve[1][row[i+1]], curve[2][row[i+2]]
		}
	}
	return true
}

// left says which of n pages the recipe keeps.
func (r Recipe) left(n int) (from, to int) { return min(r.First, n), max(min(r.First, n), n-r.Last) }

// at is the recipe for page n: a wide first page is a jacket, not two pages.
func (r Recipe) at(n int) Recipe {
	r.Split = r.Split && n > 0
	return r
}

func applyRecipe(t *task, p string) (Result, error) {
	if t.Recipe == nil {
		return Result{}, userError("badrequest")
	}
	s, err := openSource(p)
	if err != nil {
		return Result{}, err
	}
	defer s.Close()
	defer t.mem.acquire(2 * s.size)()
	all := s.pages()
	res := Result{Before: s.size, After: s.size, Pages: len(all)}
	from, to := t.Recipe.left(len(all))
	if from == to {
		return res, userError("allpages")
	}
	d, err := t.direction(t.seriesDir(p))
	if err != nil {
		return res, err
	}
	pages := all[from:to]
	made := make([][]entry, len(pages)) // nil: as it was
	err = t.each(len(pages), func(i int) error {
		data, err := pages[i].bytes()
		if err != nil {
			return err
		}
		m, format, err := decode(data)
		if err != nil || format == "gif" || movingWebP(data) { // damaged, or perhaps animated
			return nil
		}
		for _, piece := range t.Recipe.at(from+i).cook(m, d.use() != leftToRight).Pieces {
			e, err := t.encodePage(pages[i].name, format, piece)
			if err != nil {
				return err
			}
			made[i] = append(made[i], e)
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	var out []entry
	res.Changed = len(all) - len(pages)
	for i, l := range made {
		if l == nil {
			l = pages[i : i+1]
		} else {
			res.Changed++
		}
		out = append(out, l...)
	}
	if res.Changed == 0 {
		res.Note = "norecipe"
		return res, errSkipped
	}
	res.After, err = t.rewrite("recipe", s, s.rebuilt(out, true))
	return res, err
}

// encodePage makes an entry of a changed page, in the format it had where there
// is a writer for it.
func (a *App) encodePage(name, format string, m image.Image) (entry, error) {
	switch format {
	case "avif":
		format = "webp"
	case "tiff":
		format = "png"
	}
	data, err := encoded(format, m, a.Settings().Quality)
	return entry{name: name[:len(name)-len(filepath.Ext(name))] + extOf(format), data: data, size: int64(len(data))}, err
}

// tryRecipe shows what becomes of one page, without writing anything.
func (a *App) tryRecipe(r *http.Request) (any, error) {
	p, err := a.queryPath(r)
	if err != nil {
		return nil, err
	}
	in, err := readJSON[struct {
		N      int
		Recipe Recipe
		Small  bool
	}](r)
	if err != nil {
		return nil, err
	}
	s, err := openSource(p)
	if err != nil {
		return nil, err
	}
	pages := s.pages()
	s.Close()
	if in.N < 0 || in.N >= len(pages) {
		return nil, errNoPage
	}
	from, to := in.Recipe.left(len(pages))
	out := map[string]any{"gone": in.N < from || in.N >= to}
	data, err := a.pageBytes(p, in.N)
	if err != nil {
		return nil, err
	}
	d, err := a.direction(a.seriesDir(p))
	if err != nil {
		return nil, err
	}
	defer a.cpu.acquire(1)()
	m, format, err := decode(data)
	if err != nil {
		return nil, userError(errText(err))
	}
	if format == "gif" || movingWebP(data) {
		in.Recipe = Recipe{}
	}
	c := in.Recipe.at(in.N).cook(m, d.use() != leftToRight)
	out["cropped"], out["coloured"], out["changed"] = c.Cropped, c.Coloured, c.Pieces != nil
	if c.Pieces == nil {
		c.Pieces = []image.Image{m}
	}
	var pictures [][]byte // JSON carries them as base64
	for _, piece := range c.Pieces {
		b := piece.Bounds()
		w := min(b.Dx(), 1100)
		if in.Small {
			w = min(b.Dx(), 300)
		}
		jpg, err := jpegBytes(scale(piece, b, w, b.Dy()*w/b.Dx()), 88)
		if err != nil {
			return nil, err
		}
		pictures = append(pictures, jpg)
	}
	out["pictures"], out["width"] = pictures, c.Pieces[0].Bounds().Dx()
	return out, nil
}

func (a *App) recipeRoutes(api *http.ServeMux) {
	api.HandleFunc("POST /api/recipe", reply(a.tryRecipe))
	api.HandleFunc("GET /api/recipes", reply(func(*http.Request) (any, error) {
		return a.recipes()
	}))
	api.HandleFunc("PUT /api/recipes", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[[]Recipe](r)
		if err != nil || len(in) > 200 {
			return nil, userError("badrequest")
		}
		for _, r := range in {
			if err := r.check(); err != nil || r.Name == "" {
				return nil, userError("badrequest")
			}
		}
		js, _ := json.Marshal(in)
		_, err = a.db.Exec(`INSERT OR REPLACE INTO meta VALUES ('recipes', ?)`, string(js))
		return nil, err
	}))
}

func (a *App) recipes() ([]Recipe, error) {
	out, js := []Recipe{}, "[]"
	a.db.QueryRow(`SELECT value FROM meta WHERE key = 'recipes'`).Scan(&js)
	err := json.Unmarshal([]byte(js), &out)
	return out, err
}
