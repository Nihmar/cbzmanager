package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type file struct {
	path, root, series string
	kind               Kind
	number             int
	size, mtime        int64
}

func (f file) etag() string { return makeEtag(f.mtime, f.size) }

func newFile(root, series, path string, st fs.FileInfo) file {
	kind, number := classify(filepath.Base(path))
	return file{path, root, series, kind, number, st.Size(), st.ModTime().UnixNano()}
}

// Series is one row of the library grid.
type Series struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Volumes  int    `json:"volumes"`
	Chapters int    `json:"chapters"`
	Others   int    `json:"others"` // specials, unrecognised names, backups
	CBR      int    `json:"cbr"`
	Bad      int    `json:"bad"`     // archives with damaged pages
	ToWebP   int    `json:"toWebp"`  // archives nobody converted
	Copies   int    `json:"copies"`  // pages that are there already, when somebody looked
	Pages    int    `json:"pages"`   // of the archives looked into
	PerPage  int64  `json:"perPage"` // bytes for a page of those
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"` // unix seconds, newest file
	LTR      bool   `json:"ltr"`      // the covers depend on it
}

// ScanResult describes the last finished scan.
type ScanResult struct {
	Finished time.Time `json:"finished"`
	Millis   int64     `json:"millis"`
	Files    int       `json:"files"`
	Added    int       `json:"added"`
	Changed  int       `json:"changed"`
	Removed  int       `json:"removed"`
	Errors   []string  `json:"errors"` // series that could not be read
}

var errScanning = errors.New("a scan is already running")

// Scan brings the index in line with the disk. It only reads. What cannot be
// read keeps its old entries, so a network hiccup never empties the library.
// A library added meanwhile is read too.
func (a *App) Scan() (*ScanResult, error) {
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return nil, errScanning
	}
	a.scanning = true
	a.mu.Unlock()

	start := time.Now()
	res := &ScanResult{Errors: []string{}}
	var err error
	for done := map[string]bool{}; ; {
		err = errors.Join(err, a.dropStrangers())
		a.mu.Lock()
		i := slices.IndexFunc(a.settings.Libraries, func(l string) bool { return !done[l] })
		if i < 0 {
			break // and keep the lock: a library added from now on finds no scan running
		}
		root := a.settings.Libraries[i]
		a.mu.Unlock()
		done[root] = true
		if e := a.scanRoot(root, res); e != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", root, e))
		}
	}
	defer a.mu.Unlock()
	res.Finished = time.Now()
	res.Millis = time.Since(start).Milliseconds()
	if res.Added+res.Changed+res.Removed > 0 {
		a.changes.Add(1)
	}

	a.scanning = false
	a.lastErr = ""
	if err != nil {
		a.lastErr = err.Error()
		return nil, err
	}
	a.last = res
	return res, nil
}

// dropStrangers forgets the files of what is no library any more: one removed
// while it was being read has them back in the index.
func (a *App) dropStrangers() error {
	js, _ := json.Marshal(append([]string{}, a.Settings().Libraries...))
	r, err := a.db.Exec(`DELETE FROM files WHERE root NOT IN (SELECT value FROM json_each(?))`, string(js))
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n > 0 {
		a.changes.Add(1)
	}
	return nil
}

func (a *App) scanAndLog() {
	r, err := a.Scan()
	if err != nil {
		log.Printf("scan: %v", err)
		return
	}
	log.Printf("scan: %d files in %d ms (%d new, %d changed, %d gone, %d unreadable series)",
		r.Files, r.Millis, r.Added, r.Changed, r.Removed, len(r.Errors))
}

func (a *App) scanRoot(root string, res *ScanResult) error {
	old, err := a.indexed(root)
	if err != nil {
		return err
	}
	found, failed, err := walkLibrary(root)
	if err != nil {
		return err
	}
	if len(found) == 0 && len(old) > 0 {
		return errors.New("the library looks empty: is the disk mounted? The index was left as it was")
	}
	res.Files += len(found)

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	put, err := tx.Prepare(`INSERT OR REPLACE INTO files VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	for _, f := range found {
		prev, known := old[f.path]
		delete(old, f.path)
		if known && prev == f {
			continue
		}
		if known {
			res.Changed++
			if err := outdate(tx, f.path, f.etag()); err != nil {
				return err
			}
		} else {
			res.Added++
		}
		if _, err := put.Exec(f.path, f.root, f.series, f.kind, f.number, f.size, f.mtime); err != nil {
			return err
		}
	}
	for p, f := range old { // whatever is left was not seen on disk
		if _, bad := failed[f.series]; bad {
			res.Files++
			continue
		}
		if err := forget(tx, p); err != nil {
			return err
		}
		res.Removed++
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for series, e := range failed {
		log.Printf("scan: %s: %v", series, e)
		res.Errors = append(res.Errors, filepath.Base(series))
	}
	return nil
}

// walkLibrary lists every archive below root. Each first-level folder is one
// series; its subfolders ("Specials") belong to it. Archives lying directly in
// root have no series and are skipped. failed holds the series that could not
// be read completely.
func walkLibrary(root string) (found []file, failed map[string]error, err error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil, err
	}
	failed = map[string]error{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	// Listing is latency bound on a network share, not CPU bound.
	slots := make(chan struct{}, 16)
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			series := filepath.Join(root, e.Name())
			files, err := walkSeries(root, series)
			mu.Lock()
			defer mu.Unlock()
			found = append(found, files...)
			if err != nil {
				failed[series] = err
			}
		})
	}
	wg.Wait()
	return found, failed, nil
}

func walkSeries(root, series string) ([]file, error) {
	var out []file
	var firstErr error
	fail := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	filepath.WalkDir(series, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			fail(err)
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !isArchive(d.Name()) {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) { // deleted meanwhile: simply gone
				fail(err)
			}
			return nil
		}
		out = append(out, newFile(root, series, p, st))
		return nil
	})
	return out, firstErr
}

func (a *App) indexed(root string) (map[string]file, error) {
	rows, err := a.db.Query(`SELECT * FROM files WHERE root = ?`, root)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]file{}
	for rows.Next() {
		var f file
		if err := rows.Scan(&f.path, &f.root, &f.series, &f.kind, &f.number, &f.size, &f.mtime); err != nil {
			return nil, err
		}
		out[f.path] = f
	}
	return out, rows.Err()
}

// outdate drops what was known about an earlier version of a file.
func outdate(tx execer, path, etag string) error {
	_, err := tx.Exec(`DELETE FROM info WHERE path = ? AND etag <> ?`, path, etag)
	return err
}

func forget(tx execer, path string) error {
	for _, q := range []string{`DELETE FROM files WHERE path = ?`, `DELETE FROM info WHERE path = ?`, `DELETE FROM thumbs WHERE path = ?`, `DELETE FROM signs WHERE path = ?`} {
		if _, err := tx.Exec(q, path); err != nil {
			return err
		}
	}
	return nil
}

// touch updates the index after the server itself wrote, moved or removed path.
func (a *App) touch(path string) {
	a.changes.Add(1)
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = forget(a.db, path)
	} else if err == nil && st.IsDir() { // back from the trash
		var files []file
		files, err = walkSeries("", path)
		for _, f := range files {
			a.touch(f.path)
		}
	} else if err == nil {
		for _, root := range a.Settings().Libraries {
			rel, e := filepath.Rel(root, path)
			top, _, below := strings.Cut(rel, string(filepath.Separator))
			if e != nil || !filepath.IsLocal(rel) || !below || !isArchive(path) {
				continue
			}
			f := newFile(root, filepath.Join(root, top), path, st)
			_, err = a.db.Exec(`INSERT OR REPLACE INTO files VALUES (?, ?, ?, ?, ?, ?, ?)`,
				f.path, f.root, f.series, f.kind, f.number, f.size, f.mtime)
			break
		}
		if err == nil {
			err = outdate(a.db, path, etagOf(st))
		}
		if err == nil && isArchive(path) { // or it counts as never looked into
			_, err = a.info(path, st)
		}
	}
	if err != nil {
		log.Printf("index %s: %v", path, err)
	}
}

// unconverted picks the archives worth converting to WebP. A page that would grow
// stays as it is, so what was tried once, or is mostly WebP, is done; what nobody
// looked into yet counts.
const unconverted = `(lower(files.path) LIKE '%.cbz' AND kind <> 'backup' AND (info.path IS NULL OR ` + worthWebP + `))`

const worthWebP = `NOT tried AND pages - json_array_length(problems) > 2 * webp`

func (a *App) Series() ([]Series, error) {
	rows, err := a.db.Query(`
		SELECT series, SUM(kind = 'volume'), SUM(kind = 'chapter'),
		       SUM(kind NOT IN ('volume', 'chapter')),
		       SUM(lower(files.path) LIKE '%.cbr'), SUM(ifnull(problems, '[]') <> '[]'),
		       SUM(` + unconverted + `),
		       ifnull((SELECT pages FROM copies c WHERE c.series = files.series), 0),
		       SUM(ifnull(pages, 0)), ifnull(SUM(size) FILTER (WHERE pages > 0) / SUM(pages), 0), SUM(size), MAX(mtime) / 1000000000,
		       ifnull((SELECT CASE chosen WHEN '' THEN found ELSE chosen END FROM directions d WHERE d.series = files.series), '') = 'ltr'
		FROM files LEFT JOIN info ON info.path = files.path GROUP BY files.series`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Series{}
	for rows.Next() {
		var s Series
		if err := rows.Scan(&s.Path, &s.Volumes, &s.Chapters, &s.Others, &s.CBR, &s.Bad, &s.ToWebP, &s.Copies, &s.Pages, &s.PerPage, &s.Size, &s.Modified, &s.LTR); err != nil {
			return nil, err
		}
		s.Name = filepath.Base(s.Path)
		out = append(out, s)
	}
	return out, rows.Err()
}

// Shelf is a series that has volumes, as they stand one beside the other.
type Shelf struct {
	Name    string      `json:"name"`
	Path    string      `json:"path"`
	LTR     bool        `json:"ltr"`
	Volumes []ShelfBook `json:"volumes"`
}

type ShelfBook struct {
	Number int    `json:"number"`
	Path   string `json:"path"`
	Etag   string `json:"etag"`
	Pages  int    `json:"pages"` // 0: nobody looked into it yet
}

// shelves lists the volumes of every series, or of the one asked for.
func (a *App) shelves(series string) ([]Shelf, error) {
	if series != "" { // or a folder in it
		series = a.seriesDir(filepath.Join(series, "x"))
	}
	rows, err := a.db.Query(`SELECT files.series, number, files.path, mtime, size, ifnull(pages, 0),
			ifnull(CASE chosen WHEN '' THEN found ELSE chosen END, '') = 'ltr'
		FROM files LEFT JOIN info ON info.path = files.path LEFT JOIN directions d ON d.series = files.series
		WHERE kind = 'volume' AND ?1 IN ('', files.series) ORDER BY files.series, number, files.path`, series)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Shelf{}
	for rows.Next() {
		var s Shelf
		var b ShelfBook
		var mtime, size int64
		if err := rows.Scan(&s.Path, &b.Number, &b.Path, &mtime, &size, &b.Pages, &s.LTR); err != nil {
			return nil, err
		}
		b.Etag = makeEtag(mtime, size)
		if len(out) == 0 || out[len(out)-1].Path != s.Path {
			s.Name = filepath.Base(s.Path)
			out = append(out, s)
		}
		last := &out[len(out)-1]
		last.Volumes = append(last.Volumes, b)
	}
	return out, rows.Err()
}

// coverOrder puts first the archive whose first page stands for a series: the
// first volume, else the first chapter, else the first name.
const coverOrder = `CASE kind WHEN 'volume' THEN 0 WHEN 'chapter' THEN 1 WHEN 'backup' THEN 3 ELSE 2 END, number, path`

func (a *App) coverFile(series string) (path string, err error) {
	err = a.db.QueryRow(`SELECT path FROM files WHERE series = ? ORDER BY `+coverOrder+` LIMIT 1`, series).Scan(&path)
	return path, err
}
