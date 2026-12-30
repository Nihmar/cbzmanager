package main

import (
	"bufio"
	"database/sql"
	"errors"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// How a series is read.
const (
	rightToLeft = "rtl"
	leftToRight = "ltr"
	vertical    = "vertical" // one long strip: webtoons
)

const directionSchema = `
CREATE TABLE IF NOT EXISTS directions (
  series TEXT PRIMARY KEY,
  chosen TEXT NOT NULL DEFAULT '', -- by the user; '' leaves it to what was found
  found  TEXT NOT NULL DEFAULT ''  -- by looking at the first file opened
) WITHOUT ROWID;`

type Direction struct {
	Chosen string `json:"chosen"`
	Found  string `json:"found"`
}

func (d Direction) use() string {
	switch {
	case d.Chosen != "":
		return d.Chosen
	case d.Found != "":
		return d.Found
	}
	return rightToLeft
}

// seriesDir is the folder whose files are read in the same way as p: the
// series in a library, elsewhere the folder p lies in.
func (a *App) seriesDir(p string) string {
	for _, root := range a.Settings().Libraries {
		rel, err := filepath.Rel(root, p)
		if top, _, below := strings.Cut(rel, string(filepath.Separator)); err == nil && filepath.IsLocal(rel) && below {
			return filepath.Join(root, top)
		}
	}
	return filepath.Dir(p)
}

func (a *App) direction(series string) (d Direction, err error) {
	err = a.db.QueryRow(`SELECT chosen, found FROM directions WHERE series = ?`, series).Scan(&d.Chosen, &d.Found)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return d, err
}

func (a *App) setDirection(series string, d Direction) error {
	if !slices.Contains([]string{"", rightToLeft, leftToRight, vertical}, d.Chosen) {
		return userError("badrequest")
	}
	before, err := a.direction(series)
	if err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT OR REPLACE INTO directions VALUES (?, ?, ?)`, series, d.Chosen, d.Found); err != nil {
		return err
	}
	if (before.use() == leftToRight) != (d.use() == leftToRight) { // the front of a jacket is on the other side
		from, to := below(series)
		if _, err := a.db.Exec(`DELETE FROM thumbs WHERE page = ? AND path > ? AND path < ?`, coverPage, from, to); err != nil {
			return err
		}
		a.changes.Add(1)
	}
	return nil
}

// below gives the bounds between which all the paths in dir lie.
func below(dir string) (from, to string) {
	dir = strings.TrimSuffix(dir, string(filepath.Separator))
	return dir + string(filepath.Separator), dir + string(rune(filepath.Separator+1))
}

type pageSize [2]int // width and height; 0, 0 when unknown

func (e entry) pageSize() (s pageSize) {
	r, err := e.open()
	if err != nil {
		return s
	}
	defer r.Close()
	b := bufio.NewReaderSize(r, 64<<10)
	head, _ := b.Peek(64 << 10)
	turned := orientation(head) > 4
	cfg, _, err := image.DecodeConfig(b)
	if err != nil {
		return s
	}
	if turned {
		return pageSize{cfg.Height, cfg.Width}
	}
	return pageSize{cfg.Width, cfg.Height}
}

// pageSizes reads the beginning of the pages. In a CBR that would take a pass
// over the whole file for each of them, so those stay unknown.
func pageSizes(ar *archive, pages []entry) []pageSize {
	out := make([]pageSize, len(pages))
	if ar.rar != "" {
		return out
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for i, e := range pages {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			safely(func() error { out[i] = e.pageSize(); return nil })
		})
	}
	wg.Wait()
	return out
}

// guessDirection tells webtoons by the shape of their pages. Most are strips,
// at least twice as high as wide; some are cut into pieces shaped almost like
// the pages of a book, and there the genre decides. Measured on 170 series.
func guessDirection(sizes []pageSize, info *ComicInfo) string {
	var ratios []float64
	for _, s := range sizes {
		if s[0] > 0 {
			ratios = append(ratios, float64(s[1])/float64(s[0]))
		}
	}
	ratio := 0.0
	if slices.Sort(ratios); len(ratios) > 0 {
		ratio = ratios[len(ratios)/2]
	}
	about, manga := "", ""
	if info != nil {
		about = strings.ToLower(info.Fields["Genre"] + "," + info.Fields["Tags"] + "," + info.Fields["Format"])
		manga = info.Fields["Manga"]
	}
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(about, w) })
	}
	switch {
	case ratio >= 1.85, ratio >= 1.55 && has("webtoon", "long strip", "manhwa", "manhua"):
		return vertical
	case manga == "YesAndRightToLeft":
		return rightToLeft
	case manga == "No", has("manhwa", "manhua"): // printed ones
		return leftToRight
	}
	return rightToLeft
}

// directionOf is how the series of an open archive is read. The first time it
// looks at some of the pages.
func (a *App) directionOf(p string, ar *archive) (Direction, error) {
	series := a.seriesDir(p)
	d, err := a.direction(series)
	pages := ar.pages()
	if err != nil || d.Found != "" || ar.rar != "" || len(pages) == 0 {
		return d, err
	}
	const most = 10
	var some []entry
	for i := range min(most, len(pages)) {
		some = append(some, pages[i*len(pages)/min(most, len(pages))])
	}
	var info *ComicInfo
	if e := ar.comicInfo(); e != nil {
		if data, err := e.bytes(); err == nil {
			info, _ = parseComicInfo(data)
		}
	}
	d.Found = guessDirection(pageSizes(ar, some), info)
	return d, a.setDirection(series, d)
}

func (a *App) directionRoutes(api *http.ServeMux) {
	api.HandleFunc("PUT /api/direction", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[struct{ Direction string }](r)
		if err != nil {
			return nil, err
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			p = filepath.Join(p, "x")
		}
		series := a.seriesDir(p)
		d, err := a.direction(series)
		if err != nil {
			return nil, err
		}
		d.Chosen = in.Direction
		return d, a.setDirection(series, d)
	}))
	api.HandleFunc("GET /api/sizes", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.queryPath(r)
		var ar *archive
		if err == nil {
			ar, err = openArchive(p)
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		defer ar.Close()
		sizes := pageSizes(ar, ar.pages())
		writeJSON(w, http.StatusOK, sizes)
	})
}
