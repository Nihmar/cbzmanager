package main

import (
	"database/sql"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/image/draw"
)

// Pages that look like others, though not the same byte for byte: notices of
// the translators, advertisements. Every page is known by a tiny grey picture.
// Reading them takes a job; looking for the similar ones then takes no disk.

const alikeSchema = `
CREATE TABLE IF NOT EXISTS signs (path TEXT PRIMARY KEY, etag TEXT NOT NULL, data BLOB NOT NULL);`

const (
	signWidth, signHeight = 24, 36
	signSize              = signWidth * signHeight
	leastAlike            = 50 // below this everything looks alike
)

// signOf is empty paper for a page that cannot be decoded.
func signOf(data []byte) []byte {
	g := image.NewGray(image.Rect(0, 0, signWidth, signHeight))
	m, _, err := decode(data)
	if err != nil {
		draw.Draw(g, g.Rect, image.White, image.Point{}, draw.Src)
		return g.Pix
	}
	// First to the size of a thumbnail, where the averages are still true.
	small := shrink(m, m.Bounds())
	draw.BiLinear.Scale(g, g.Rect, small, small.Rect, draw.Src, nil)
	return g.Pix
}

// alike is how much two pages look alike, in %.
func alike(x, y []byte) int {
	sum := 0
	for i := range x {
		sum += abs(int(x[i]) - int(y[i]))
	}
	return max(0, 100-sum*400/(255*len(x)))
}

// isBlank: such pages look like any other with little on it.
func isBlank(sign []byte) bool {
	sum := 0
	for _, v := range sign {
		sum += 255 - int(v)
	}
	return sum < 14*len(sign)
}

func readSigns(t *task, p string) (Result, error) {
	st, err := os.Stat(p)
	if err != nil {
		return Result{}, err
	}
	res := Result{Before: st.Size()}
	var etag string
	if t.db.QueryRow(`SELECT etag FROM signs WHERE path = ?`, p).Scan(&etag); etag == etagOf(st) {
		return res, errSkipped
	}
	s, err := openSource(p)
	if err != nil {
		return res, err
	}
	defer s.Close()
	pages := s.pages()
	res.Pages = len(pages)
	signs := make([]byte, len(pages)*signSize)
	err = t.each(len(pages), func(i int) error {
		data, err := pages[i].bytes()
		if err != nil && diskError(err) {
			return err
		}
		copy(signs[i*signSize:], signOf(data))
		return nil
	})
	if err != nil {
		return res, err
	}
	_, err = t.db.Exec(`INSERT OR REPLACE INTO signs VALUES (?, ?, ?)`, p, s.etag, signs)
	return res, err
}

type AlikePage struct {
	File  int  `json:"file"`
	N     int  `json:"n"`
	Alike int  `json:"alike"`
	Blank bool `json:"blank"`
}

// Sample is a page the user chose. Once its file changed (Etag) the number may
// be that of another page.
type Sample struct {
	Path string
	N    int
	Etag string
}

// Alike holds the pages of a series that look like one of the samples.
type Alike struct {
	Path   string      `json:"path"` // of the series
	Files  []CopyFile  `json:"files"`
	Unread []string    `json:"unread"` // files nobody looked into yet
	Pages  []AlikePage `json:"pages"`
	Gone   []int       `json:"gone"` // samples that are no longer there
}

func (a *App) findAlike(series string, samples []Sample) (*Alike, error) {
	rows, err := a.db.Query(`SELECT files.path, mtime, size, signs.etag, signs.data FROM files LEFT JOIN signs ON signs.path = files.path
		WHERE series = ? AND kind <> 'backup' AND lower(files.path) LIKE '%.cbz' ORDER BY kind DESC, number, files.path`, series)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &Alike{Path: series, Files: []CopyFile{}, Unread: []string{}, Pages: []AlikePage{}, Gone: []int{}}
	var signs [][]byte
	etags := map[string]string{}
	for rows.Next() {
		var p string
		var mtime, size int64
		var etag sql.NullString
		var data []byte
		if err := rows.Scan(&p, &mtime, &size, &etag, &data); err != nil {
			return nil, err
		}
		etags[p] = makeEtag(mtime, size)
		if etag.String != etags[p] {
			out.Unread = append(out.Unread, p)
			continue
		}
		out.Files = append(out.Files, CopyFile{p, filepath.Base(p), etag.String, len(data) / signSize})
		signs = append(signs, data)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	at := func(file, n int) []byte { return signs[file][n*signSize:][:signSize] }
	var wanted [][]byte
	for n, s := range samples {
		if s.Etag != "" && s.Etag != etags[s.Path] {
			out.Gone = append(out.Gone, n)
			continue
		}
		i := slices.IndexFunc(out.Files, func(f CopyFile) bool { return f.Path == s.Path })
		if i < 0 { // not read yet: it will be
			continue
		}
		if s.N < 0 || s.N >= out.Files[i].Pages {
			return nil, errNoPage
		}
		wanted = append(wanted, at(i, s.N))
	}
	for i, f := range out.Files {
		for n := range f.Pages {
			best := 0
			for _, w := range wanted {
				best = max(best, alike(w, at(i, n)))
			}
			if best >= leastAlike {
				out.Pages = append(out.Pages, AlikePage{i, n, best, isBlank(at(i, n))})
			}
		}
	}
	slices.SortStableFunc(out.Pages, func(x, y AlikePage) int { return y.Alike - x.Alike })
	out.Pages = out.Pages[:min(len(out.Pages), 3000)]
	return out, nil
}

func (a *App) alikeRoutes(api *http.ServeMux) {
	api.HandleFunc("POST /api/alike", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[[]Sample](r)
		if err != nil {
			return nil, err
		}
		if len(in) == 0 || len(in) > 20 {
			return nil, userError("badrequest")
		}
		return a.findAlike(a.seriesDir(filepath.Join(p, "x")), in)
	}))
}
