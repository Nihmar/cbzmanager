package main

import (
	"cmp"
	"database/sql"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

// How far every file was read. It cannot be found again on the disk, so it is
// kept when a file goes: it may come back from the trash.
const readingSchema = `
CREATE TABLE IF NOT EXISTS reading (
  path TEXT PRIMARY KEY, page INTEGER NOT NULL, pages INTEGER NOT NULL, -- page counts from 0
  part REAL NOT NULL,    -- of the page, from 0 to 1: a strip is many screens high
  done INTEGER NOT NULL, -- read to the end at least once
  time INTEGER NOT NULL  -- unix milliseconds; 0: not to be continued
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS reading_time ON reading(time);`

// Reading is how far one file was read.
type Reading struct {
	Page  int     `json:"page"`
	Pages int     `json:"pages"`
	Part  float64 `json:"part"`
	Done  bool    `json:"done"`
}

func (r Reading) ended() bool { return r.Page+1 >= r.Pages }

// sortReading puts the files of a folder in the order they are read: volumes,
// then the chapters that are in none yet, then the rest.
func sortReading(names []string) {
	numbered := titledFiles(names)
	type key struct{ rank, number int }
	keys := map[string]key{}
	for _, name := range names {
		kind, n := classify(name)
		k := key{2, n}
		switch t, titled := numbered[name]; {
		case kind == Volume:
			k.rank = 0
		case kind == Chapter:
			k.rank = 1
		case kind == Backup:
			k.rank = 3
		case titled:
			k.rank = 1
			k.number, _ = strconv.Atoi(t.number)
		}
		keys[name] = k
	}
	slices.SortFunc(names, func(a, b string) int {
		x, y := keys[a], keys[b]
		return cmp.Or(cmp.Compare(x.rank, y.rank), cmp.Compare(x.number, y.number), cmp.Compare(a, b))
	})
}

func (a *App) saveReading(p string, r Reading) error {
	if r.Pages < 1 || r.Page < 0 || r.Page >= r.Pages || r.Part < 0 || r.Part > 1 {
		return userError("badrequest")
	}
	_, err := a.db.Exec(`INSERT INTO reading VALUES (?1, ?2, ?3, ?6, ?4, ?5)
		ON CONFLICT DO UPDATE SET page = ?2, pages = ?3, part = ?6, done = max(done, ?4), time = ?5`,
		p, r.Page, r.Pages, r.ended(), time.Now().UnixMilli(), r.Part)
	return err
}

// readings are those of the files in dir.
func (a *App) readings(dir string) (map[string]*Reading, error) {
	from, to := below(dir)
	rows, err := a.db.Query(`SELECT path, page, pages, part, done FROM reading WHERE path > ? AND path < ?`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*Reading{}
	for rows.Next() {
		var p string
		r := &Reading{}
		if err := rows.Scan(&p, &r.Page, &r.Pages, &r.Part, &r.Done); err != nil {
			return nil, err
		}
		out[p] = r
	}
	return out, rows.Err()
}

// mark notes files as read or unread, or takes their series out of those to
// go on with.
func (a *App) mark(paths []string, state string) error {
	for i, p := range paths {
		p, err := a.resolve(p)
		if err != nil {
			return err
		}
		paths[i] = p
	}
	q := map[string]string{
		"read": `INSERT INTO reading VALUES (?1, 0, 1, 0, 1, CAST(unixepoch('subsec') * 1000 AS INTEGER))
			ON CONFLICT DO UPDATE SET page = pages - 1, part = 0, done = 1, time = CAST(unixepoch('subsec') * 1000 AS INTEGER)`,
		"unread": `DELETE FROM reading WHERE path = ?`,
		"hidden": `UPDATE reading SET time = 0 WHERE path IN (SELECT path FROM files WHERE series = (SELECT series FROM files WHERE path = ?))`,
	}[state]
	if q == "" {
		return userError("badrequest")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range paths {
		if _, err := tx.Exec(q, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Continue is a file to go on reading with.
type Continue struct {
	Series string `json:"series"` // its folder
	Name   string `json:"name"`
	Path   string `json:"path"`
	Etag   string `json:"etag"`
	*Reading
}

// toContinue lists the series read lately, each with the file and the page to
// go on from: where the reader stopped, or the next file not read yet.
func (a *App) toContinue() ([]Continue, error) {
	const most = 12
	rows, err := a.db.Query(`SELECT series, path FROM (
		SELECT series, files.path, time, ROW_NUMBER() OVER (PARTITION BY series
			ORDER BY time DESC, kind = 'volume', number DESC, files.path DESC) AS nr
		FROM reading JOIN files USING (path) WHERE time > 0)
		WHERE nr = 1 ORDER BY time DESC, series`)
	if err != nil {
		return nil, err
	}
	var last [][2]string
	for rows.Next() {
		var l [2]string
		if err := rows.Scan(&l[0], &l[1]); err != nil {
			rows.Close()
			return nil, err
		}
		last = append(last, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []Continue{}
	for _, l := range last {
		if len(out) == most {
			break
		}
		c, err := a.goOn(l[0], l[1])
		if err != nil {
			return nil, err
		}
		if c != nil {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (a *App) goOn(series, last string) (*Continue, error) {
	dir := filepath.Dir(last)
	read, err := a.readings(dir)
	if err != nil {
		return nil, err
	}
	names, etags := []string{}, map[string]string{}
	rows, err := a.db.Query(`SELECT path, mtime, size FROM files WHERE series = ?`, series)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		var mtime, size int64
		if err := rows.Scan(&p, &mtime, &size); err != nil {
			return nil, err
		}
		if filepath.Dir(p) == dir {
			names = append(names, filepath.Base(p))
			etags[filepath.Base(p)] = makeEtag(mtime, size)
		}
	}
	sortReading(names)
	at := max(0, slices.Index(names, filepath.Base(last)))
	for i, name := range names[at:] {
		p := filepath.Join(dir, name)
		r := read[p]
		if k, _ := classify(name); k == Backup || r != nil && (r.ended() || i > 0 && r.Done) {
			continue
		}
		if r == nil {
			r = &Reading{}
		}
		return &Continue{series, name, p, etags[name], r}, rows.Err()
	}
	return nil, rows.Err()
}

func (a *App) reading(p string) (*Reading, error) {
	r := &Reading{}
	err := a.db.QueryRow(`SELECT page, pages, part, done FROM reading WHERE path = ?`, p).Scan(&r.Page, &r.Pages, &r.Part, &r.Done)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

func (a *App) readingRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/reading", reply(func(*http.Request) (any, error) { return a.toContinue() }))
	api.HandleFunc("PUT /api/reading", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[Reading](r)
		if err != nil {
			return nil, err
		}
		return nil, a.saveReading(p, in)
	}))
	api.HandleFunc("POST /api/reading", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[struct {
			Paths []string
			State string
		}](r)
		if err != nil {
			return nil, err
		}
		return nil, a.mark(in.Paths, in.State)
	}))
}
