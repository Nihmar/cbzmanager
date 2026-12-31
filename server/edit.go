package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/webp"
	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
)

// An edit is a list of pages in the browser: pages of the archive by position,
// and new or changed ones by the number of their picture, kept here. Nothing
// touches the archive until the list is saved, and closing the browser loses
// nothing.
const editSchema = `
CREATE TABLE IF NOT EXISTS edits (
  path TEXT PRIMARY KEY, etag TEXT NOT NULL, state TEXT NOT NULL, time INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS pictures (
  id INTEGER PRIMARY KEY AUTOINCREMENT, path TEXT NOT NULL, time INTEGER NOT NULL, data BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS pictures_path ON pictures(path);`

const keepEdits = 60 // days an unfinished edit waits

// Page points to a picture: Picture when set, otherwise position N.
type Page struct {
	N       int    `json:"n"`
	Picture int64  `json:"picture"`
	Name    string `json:"name"`
}

// Picture describes a stored picture to the browser.
type Picture struct {
	Picture int64  `json:"picture"`
	Ext     string `json:"ext"`
	Size    int    `json:"size"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

// Change is what the editor does to a page, in this order: size, colours, cuts.
type Change struct {
	Width   int     `json:"width"` // both 0: use Percent
	Height  int     `json:"height"`
	Percent float64 `json:"percent"` // 0: as it is
	// Matrix has three rows of four: red, green, blue and a constant, all from
	// 0 to 255. The browser previews the very same numbers.
	Matrix      []float64 `json:"matrix"`
	Gamma       float64   `json:"gamma"` // 0 or 1: as it is
	Cuts        []float64 `json:"cuts"`  // from 0 to 1
	Vertical    bool      `json:"vertical"`
	RightToLeft bool      `json:"rightToLeft"`
}

func (a *App) loadPage(path string, p Page) ([]byte, error) {
	if p.Picture == 0 {
		return a.pageBytes(path, p.N)
	}
	var data []byte
	err := a.db.QueryRow(`SELECT data FROM pictures WHERE id = ? AND path = ?`, p.Picture, path).Scan(&data)
	return data, err
}

func (a *App) storePicture(path string, data []byte) (Picture, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Picture{}, userError("notimage")
	}
	if format == "avif" { // few comic readers know it
		if data, err = a.fromAVIF(data); err != nil {
			return Picture{}, err
		}
		return a.storePicture(path, data)
	}
	r, err := a.db.Exec(`INSERT INTO pictures (path, time, data) VALUES (?, ?, ?)`, path, time.Now().Unix(), data)
	if err != nil {
		return Picture{}, err
	}
	id, _ := r.LastInsertId()
	if format == "jpeg" && orientation(data) > 4 {
		cfg.Width, cfg.Height = cfg.Height, cfg.Width
	}
	return Picture{id, extOf(format), len(data), cfg.Width, cfg.Height}, nil
}

func (a *App) fromAVIF(data []byte) ([]byte, error) {
	defer a.cpu.acquire(1)()
	pages, err := Change{}.apply(data, a.Settings().Quality)
	if err != nil {
		return nil, err
	}
	return pages[0], nil
}

func extOf(format string) string {
	if format == "jpeg" {
		return ".jpg"
	}
	return "." + format
}

func (a *App) changePage(path string, p Page, c Change) ([]Picture, error) {
	data, err := a.loadPage(path, p)
	if err != nil {
		return nil, err
	}
	defer a.cpu.acquire(1)()
	pieces, err := c.apply(data, a.Settings().Quality)
	if err != nil {
		return nil, err
	}
	var out []Picture
	for _, b := range pieces {
		pic, err := a.storePicture(path, b)
		if err != nil {
			return nil, err
		}
		out = append(out, pic)
	}
	return out, nil
}

// apply returns the changed page, or its pieces, in the format it had, or in
// WebP when it was AVIF.
func (c Change) apply(data []byte, quality int) ([][]byte, error) {
	src, format, err := decode(data)
	if err != nil {
		return nil, userError(errText(err))
	}
	if format == "avif" {
		format = "webp"
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if c.Width > 0 && c.Height > 0 {
		w, h = c.Width, c.Height
	} else if c.Percent > 0 {
		w, h = int(math.Round(float64(w)*c.Percent/100)), int(math.Round(float64(h)*c.Percent/100))
	}
	w, h = max(w, 1), max(h, 1)
	if float64(w)*float64(h) > maxPixels || w > 65535 || h > 65535 || format == "webp" && max(w, h) > 16383 {
		return nil, userError("toolarge")
	}
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(m, m.Rect, src, b.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(m, m.Rect, src, b, draw.Src, nil)
	}
	if err := c.recolour(m); err != nil {
		return nil, err
	}
	var out [][]byte
	for _, r := range c.pieces(w, h) {
		b, err := encoded(format, m.SubImage(r), quality)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func encoded(format string, m image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	err := encodeAs(&buf, format, m, quality)
	return buf.Bytes(), err
}

func encodeAs(w io.Writer, format string, m image.Image, quality int) error {
	switch format {
	case "jpeg":
		b := m.Bounds()
		flat := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy())) // JPEG has no transparency
		draw.Draw(flat, flat.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(flat, flat.Rect, m, b.Min, draw.Over)
		return jpeg.Encode(w, flat, &jpeg.Options{Quality: 92})
	case "webp":
		b := m.Bounds()
		own := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy())) // the encoder reads whole buffers
		draw.Draw(own, own.Rect, m, b.Min, draw.Src)
		return webp.Encode(w, own, webp.Options{Quality: quality, Method: webp.DefaultMethod})
	case "bmp":
		return bmp.Encode(w, m)
	}
	return png.Encode(w, m) // also for GIF and TIFF
}

func (c Change) recolour(m *image.NRGBA) error {
	if len(c.Matrix) == 0 && (c.Gamma == 0 || c.Gamma == 1) {
		return nil
	}
	k := c.Matrix
	if len(k) == 0 {
		k = []float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}
	}
	if len(k) != 12 || c.Gamma < 0 || slices.ContainsFunc(k, func(v float64) bool { return math.IsNaN(v) || math.Abs(v) > 1e6 }) {
		return userError("badrequest")
	}
	var curve [256]uint8
	for i := range curve {
		v := float64(i)
		if c.Gamma > 0 {
			v = 255 * math.Pow(v/255, 1/c.Gamma)
		}
		curve[i] = uint8(math.Round(v))
	}
	for i := 0; i+3 < len(m.Pix); i += 4 {
		r, g, b := float64(m.Pix[i]), float64(m.Pix[i+1]), float64(m.Pix[i+2])
		for j := range 3 {
			v := k[j*4]*r + k[j*4+1]*g + k[j*4+2]*b + k[j*4+3]
			m.Pix[i+j] = curve[uint8(max(0, min(v, 255))+0.5)]
		}
	}
	return nil
}

// pieces cuts w by h along the lines; n usable lines make n+1 pieces.
func (c Change) pieces(w, h int) []image.Rectangle {
	size := h
	if c.Vertical {
		size = w
	}
	at := []int{0, size}
	for _, p := range c.Cuts {
		if size > 1 && p > 0 && p < 1 {
			at = append(at, max(1, min(int(math.Round(p*float64(size))), size-1)))
		}
	}
	slices.Sort(at)
	at = slices.Compact(at)
	var out []image.Rectangle
	for i := 1; i < len(at); i++ {
		if c.Vertical {
			out = append(out, image.Rect(at[i-1], 0, at[i], h))
		} else {
			out = append(out, image.Rect(0, at[i-1], w, at[i]))
		}
	}
	if c.Vertical && c.RightToLeft {
		slices.Reverse(out)
	}
	return out
}

// saveEdit writes the list of pages into the archive. Everything that is not a
// page stays. Pages whose names do not follow their order are renumbered,
// since readers sort by name.
func (a *App) saveEdit(path, etag string, pages []Page, permanent bool) error {
	if isCBR(path) {
		return userError("readonly")
	}
	if len(pages) == 0 {
		return userError("allpages")
	}
	s, err := openSource(path)
	if err != nil {
		return err
	}
	defer s.Close()
	if s.etag != etag {
		return errChanged
	}
	old := s.pages()
	var out []entry
	size := s.size
	used := map[int]bool{}
	ordered := true
	for _, p := range pages {
		var e entry
		if p.Picture != 0 {
			data, err := a.loadPage(path, p)
			if err != nil {
				return err
			}
			e = entry{data: data, size: int64(len(data))}
			size += e.size
		} else {
			if p.N < 0 || p.N >= len(old) || used[p.N] {
				return userError("badrequest")
			}
			used[p.N] = true
			e = old[p.N]
		}
		if !isImage(p.Name) || strings.ContainsAny(p.Name, "\\\x00") || !fs.ValidPath(p.Name) {
			if e.name != p.Name { // typed, not found in the archive
				return userError("badname")
			}
			ordered = false
		}
		e.name = p.Name
		out = append(out, e)
	}
	out = s.rebuilt(out, ordered)
	defer a.mem.acquire(2 * size)()
	data, err := buildZip(out)
	s.Close()
	if err != nil {
		return err
	}
	if err := a.replace(newBatch(), "edit", path, etag, data, permanent); err != nil {
		return err
	}
	return a.dropEdit(path)
}

// rebuilt gives an archive other pages: numbered again when their names do not
// follow the order, and with everything that is not a page behind them.
func (s *source) rebuilt(pages []entry, ordered bool) []entry {
	for i := 1; i < len(pages); i++ {
		ordered = ordered && pages[i-1].name < pages[i].name
	}
	if !ordered {
		number(pages, max(4, padFor(len(pages))))
	}
	count := len(pages)
	for _, e := range s.entries {
		if isImage(e.name) {
			continue
		}
		if strings.EqualFold(e.name, comicInfoName) {
			e = withPageCount(e, count)
		}
		pages = append(pages, e)
	}
	return pages
}

func (a *App) dropEdit(path string) error {
	_, err := a.db.Exec(`DELETE FROM edits WHERE path = ?`, path)
	if err == nil {
		_, err = a.db.Exec(`DELETE FROM pictures WHERE path = ?`, path)
	}
	return err
}

func (a *App) tidyEdits() error {
	old := time.Now().AddDate(0, 0, -keepEdits).Unix()
	_, err := a.db.Exec(`DELETE FROM edits WHERE time < ?`, old)
	if err == nil {
		_, err = a.db.Exec(`DELETE FROM pictures WHERE time < ? AND path NOT IN (SELECT path FROM edits)`, old)
	}
	return err
}

func (a *App) editRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/edit", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		var etag, state string
		if a.db.QueryRow(`SELECT etag, state FROM edits WHERE path = ?`, p).Scan(&etag, &state) != nil {
			return map[string]any{}, nil
		}
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		return map[string]any{"state": json.RawMessage(state), "stale": etag != etagOf(st)}, nil
	}))
	api.HandleFunc("PUT /api/edit", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[struct {
			Etag  string
			State json.RawMessage
		}](r)
		if err != nil {
			return nil, err
		}
		_, err = a.db.Exec(`INSERT OR REPLACE INTO edits VALUES (?, ?, ?, ?)`, p, in.Etag, string(in.State), time.Now().Unix())
		return nil, err
	}))
	api.HandleFunc("DELETE /api/edit", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		return nil, a.dropEdit(p)
	}))
	api.HandleFunc("POST /api/edit/save", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[struct {
			Etag      string
			Pages     []Page
			Permanent bool
		}](r)
		if err != nil {
			return nil, err
		}
		return nil, a.saveEdit(p, in.Etag, in.Pages, in.Permanent)
	}))
	api.HandleFunc("POST /api/edit/page", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[struct {
			Page   Page
			Change Change
		}](r)
		if err != nil {
			return nil, err
		}
		return a.changePage(p, in.Page, in.Change)
	}))
	api.HandleFunc("POST /api/edit/add", reply(func(r *http.Request) (any, error) { // an image from the computer
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxDownload))
		if err != nil {
			return nil, userError("toolarge")
		}
		return a.storePicture(p, data)
	}))
	api.HandleFunc("POST /api/edit/fetch", reply(func(r *http.Request) (any, error) { // one from the internet
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[struct{ URL string }](r)
		if err != nil {
			return nil, err
		}
		data, err := a.web.get(r.Context(), in.URL, maxDownload)
		if err != nil {
			return nil, err
		}
		return a.storePicture(p, data)
	}))
	api.HandleFunc("GET /api/edit/picture", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.queryPath(r)
		var data []byte
		if err == nil {
			id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
			data, err = a.loadPage(p, Page{Picture: max(id, 1)})
		}
		if err == nil && r.URL.Query().Has("small") {
			var m image.Image
			release := a.cpu.acquire(1)
			if m, _, err = decode(data); err == nil {
				data, err = jpegBytes(shrink(m, m.Bounds()), 82)
			}
			release()
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		a.sendImage(w, r, data)
	})
	api.HandleFunc("GET /api/images", reply(func(r *http.Request) (any, error) {
		return a.web.search(r.Context(), r.URL.Query().Get("source"), strings.TrimSpace(r.URL.Query().Get("q")))
	}))
	api.HandleFunc("GET /api/images/show", func(w http.ResponseWriter, r *http.Request) {
		data, err := a.web.get(r.Context(), r.URL.Query().Get("url"), maxDownload)
		if err != nil {
			fail(w, r, err)
			return
		}
		a.sendImage(w, r, data)
	})
	api.HandleFunc("GET /api/comicinfo", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		return a.readInfo(p)
	}))
}

// readInfo returns the metadata of an archive, and those of the one before it.
func (a *App) readInfo(p string) (any, error) {
	load := func(p string) (*ComicInfo, string, int, error) {
		s, err := openSource(p)
		if err != nil {
			return nil, "", 0, err
		}
		defer s.Close()
		n := len(s.pages())
		e := s.comicInfo()
		if e == nil {
			return nil, "", n, nil
		}
		data, err := e.bytes()
		if err != nil {
			return nil, "", n, err
		}
		c, err := parseComicInfo(data)
		return c, strings.ToValidUTF8(string(data), "?"), n, err
	}
	c, xml, pages, err := load(p)
	bad := errors.Is(err, userError("badxml"))
	if err != nil && !bad {
		return nil, err
	}
	out := map[string]any{"exists": xml != "" || bad, "bad": bad, "xml": xml, "pages": pages, "names": infoFields,
		"guess": infoFromName(filepath.Base(p), pages), "fields": map[string]string{}, "readonly": isCBR(p)}
	if c != nil {
		out["fields"] = c.Fields
	}
	names, _ := archiveNames(filepath.Dir(p))
	if i := slices.Index(names, filepath.Base(p)); i > 0 {
		if c, _, _, err := load(filepath.Join(filepath.Dir(p), names[i-1])); err == nil && c != nil {
			out["previous"] = c.Fields
			out["previousName"] = names[i-1]
		}
	}
	return out, nil
}
