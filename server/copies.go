package main

import (
	"cmp"
	"database/sql"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
)

// The same pages more than once in a series: notices of who translated it, blank
// pages, chapters downloaded twice. They are found by the checksums and the
// sizes in the directories of the archives: no page is read or decoded.
// ponytail: only copies that are the same byte for byte; a picture that was
// compressed again needs a comparison of what is on it, days of work for a library

const copiesSchema = `
-- How many pages of a series are there already; mark tells the files looked at.
CREATE TABLE IF NOT EXISTS copies (series TEXT PRIMARY KEY, mark TEXT NOT NULL, pages INTEGER NOT NULL, size INTEGER NOT NULL) WITHOUT ROWID;`

const (
	copiesIn   = `(kind <> 'backup' AND lower(path) LIKE '%.cbz')`
	copiesMark = `COUNT(*) || ' ' || SUM(size) || ' ' || MAX(mtime)`
)

// Copies are the repeated pages of a series, those found most often first.
type Copies struct {
	Files  []CopyFile  `json:"files"`
	Groups []CopyGroup `json:"groups"`
}

type CopyFile struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Etag  string `json:"etag"`
	Pages int    `json:"pages"`
}

type CopyGroup struct {
	Size int64    `json:"size"`
	At   [][2]int `json:"at"` // which file and which page, from 0, in reading order
}

// Cut says which pages to delete from the archive read as Etag.
type Cut struct {
	Pages string `json:"pages"`
	Etag  string `json:"etag"`
}

// pageCopies looks for the repeated pages of a series and keeps their number.
func (a *App) pageCopies(series string) (*Copies, error) {
	var mark sql.NullString
	var paths []string
	if err := a.db.QueryRow(`SELECT `+copiesMark+` FROM files WHERE series = ? AND `+copiesIn, series).Scan(&mark); err != nil {
		return nil, err
	}
	rows, err := a.db.Query(`SELECT path FROM files WHERE series = ? AND `+copiesIn+` ORDER BY kind DESC, number, path`, series)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	type print struct {
		crc  uint32
		size int64
	}
	files, prints, errs := make([]CopyFile, len(paths)), make([][]print, len(paths)), make([]error, len(paths))
	var wg sync.WaitGroup
	busy := make(chan struct{}, 8) // waiting for the disk, not for a core
	for i, p := range paths {
		busy <- struct{}{}
		wg.Go(func() {
			defer func() { <-busy }()
			errs[i] = safely(func() error {
				s, err := openSource(p)
				if err != nil {
					return err
				}
				defer s.Close()
				for _, e := range s.pages() {
					prints[i] = append(prints[i], print{e.zf.CRC32, e.size})
				}
				files[i] = CopyFile{p, filepath.Base(p), s.etag, len(prints[i])}
				return nil
			})
		})
	}
	wg.Wait()
	for _, err := range errs {
		// One that is gone or damaged has nothing to compare; a disk that does
		// not answer says nothing about the pages.
		if err != nil && diskError(err) && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	at := map[print][][2]int{}
	for i, list := range prints {
		for n, k := range list {
			if k.size > 0 {
				at[k] = append(at[k], [2]int{i, n})
			}
		}
	}
	out := &Copies{Files: files, Groups: []CopyGroup{}}
	var pages int
	var size int64
	for k, places := range at {
		if more := len(places) - 1; more > 0 {
			out.Groups = append(out.Groups, CopyGroup{k.size, places})
			pages += more
			size += int64(more) * k.size
		}
	}
	slices.SortFunc(out.Groups, func(x, y CopyGroup) int {
		return cmp.Or(len(y.At)-len(x.At), x.At[0][0]-y.At[0][0], x.At[0][1]-y.At[0][1])
	})
	_, err = a.db.Exec(`INSERT OR REPLACE INTO copies VALUES (?, ?, ?, ?)`, series, mark.String, pages, size)
	return out, err
}

func lookCopies(t *task, series string) (Result, error) {
	c, err := t.pageCopies(series)
	if err != nil {
		return Result{}, err
	}
	res := Result{Pages: len(c.Files)}
	for _, g := range c.Groups {
		res.Changed += len(g.At) - 1
	}
	if res.Changed == 0 {
		res.Note = "nocopies"
		return res, errSkipped
	}
	return res, nil
}

// afterCopies tells the open pages, once: the search changes no file.
func afterCopies(a *App, _ *Job, _ bool) error {
	a.changes.Add(1)
	return nil
}

// afterDelete counts again when copies were deleted.
func afterDelete(a *App, j *Job, _ bool) error {
	for p := range j.Params.Cuts {
		_, err := a.pageCopies(a.seriesDir(p))
		a.changes.Add(1)
		return err // they are all of one series
	}
	return nil
}

func (a *App) copiesRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/copies", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		return a.pageCopies(p)
	}))
	// The series whose files changed since the last time.
	api.HandleFunc("POST /api/copies/look", reply(func(*http.Request) (any, error) {
		n, err := a.queueFound("copies", "user", `SELECT series FROM files WHERE `+copiesIn+` GROUP BY series
			HAVING `+copiesMark+` <> ifnull((SELECT mark FROM copies c WHERE c.series = files.series), '')
			ORDER BY series`, Params{})
		if err == nil && n == 0 {
			err = userError("lookedcopies")
		}
		return map[string]int{"series": n}, err
	}))
	api.HandleFunc("POST /api/copies", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[struct {
			Path  string
			Files []CopyCut
		}](r)
		if err != nil {
			return nil, err
		}
		cuts, paths := map[string]Cut{}, []string{}
		for _, f := range in.Files {
			p, err := a.resolve(f.Path)
			if err != nil {
				return nil, err
			}
			if _, err := parsePages(f.Pages, 1); err != nil || !isCBZ(p) || f.Etag == "" || cuts[p].Etag != "" || a.seriesDir(p) != filepath.Clean(in.Path) {
				return nil, userError("badrequest")
			}
			cuts[p] = f.Cut
			paths = append(paths, p)
		}
		if len(paths) == 0 {
			return nil, userError("nofiles")
		}
		id, err := a.enqueue("delete", "user", filepath.Base(in.Path), paths, Params{Cuts: cuts})
		return map[string]int64{"id": id}, err
	}))
}

// CopyCut is what the page of the copies asks for one archive.
type CopyCut struct {
	Path string
	Cut
}
