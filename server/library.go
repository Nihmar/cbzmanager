package main

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS files (
  path   TEXT PRIMARY KEY, -- relative to the library, slash separated
  series TEXT NOT NULL,    -- first path element
  kind   TEXT NOT NULL,
  number INTEGER NOT NULL,
  size   INTEGER NOT NULL,
  mtime  INTEGER NOT NULL  -- unix nanoseconds
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS files_series ON files(series, kind, number);
CREATE TABLE IF NOT EXISTS covers (
  series TEXT PRIMARY KEY, path TEXT NOT NULL, etag TEXT NOT NULL, jpeg BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`

type file struct {
	path, series string
	kind         Kind
	number       int
	size, mtime  int64
}

// Series is one row of the library grid.
type Series struct {
	Name     string `json:"name"`
	Volumes  int    `json:"volumes"`
	Chapters int    `json:"chapters"`
	Others   int    `json:"others"` // specials, unrecognised names, backups
	CBR      int    `json:"cbr"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"` // unix seconds, newest file
}

// ScanResult describes the last finished scan.
type ScanResult struct {
	Finished time.Time `json:"finished"`
	Millis   int64     `json:"millis"`
	Files    int       `json:"files"`
	Added    int       `json:"added"`
	Changed  int       `json:"changed"`
	Removed  int       `json:"removed"`
	Errors   []string  `json:"errors"`
}

// Library indexes the archives below root. It only ever reads root; the index
// lives in the data directory.
type Library struct {
	root string
	db   *sql.DB

	mu       sync.Mutex
	scanning bool
	last     *ScanResult
	lastErr  string
}

var errScanning = errors.New("a scan is already running")

func openLibrary(root, dataDir string) (*Library, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(root); err != nil {
		return nil, err
	} else if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	dataDir, err = filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if rel, err := filepath.Rel(root, dataDir); err == nil && filepath.IsLocal(rel) {
		return nil, errors.New("the data folder must be outside the library")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dataDir, "index.db"))+
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	l := &Library{root: root, db: db}
	if err := l.prepare(); err != nil {
		db.Close()
		return nil, err
	}
	return l, nil
}

// prepare creates the tables and drops an index built for another library.
func (l *Library) prepare() error {
	if _, err := l.db.Exec(schema); err != nil {
		return err
	}
	var prev string
	err := l.db.QueryRow(`SELECT value FROM meta WHERE key = 'root'`).Scan(&prev)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if prev == l.root {
		return nil
	}
	if _, err := l.db.Exec(`DELETE FROM files; DELETE FROM covers`); err != nil {
		return err
	}
	_, err = l.db.Exec(`INSERT OR REPLACE INTO meta VALUES ('root', ?)`, l.root)
	return err
}

// Scan brings the index in line with the disk. Series that cannot be read keep
// their old entries, so a network hiccup never empties the library.
func (l *Library) Scan() (*ScanResult, error) {
	l.mu.Lock()
	if l.scanning {
		l.mu.Unlock()
		return nil, errScanning
	}
	l.scanning = true
	l.mu.Unlock()

	res, err := l.scan()

	l.mu.Lock()
	defer l.mu.Unlock()
	l.scanning = false
	l.lastErr = ""
	if err != nil {
		l.lastErr = err.Error()
		return nil, err
	}
	l.last = res
	return res, nil
}

func (l *Library) scan() (*ScanResult, error) {
	start := time.Now()
	old, err := l.indexed()
	if err != nil {
		return nil, err
	}
	found, failed, err := walkLibrary(l.root)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 && len(old) > 0 {
		return nil, errors.New("the library looks empty: is the disk mounted? The index was left as it was")
	}

	res := &ScanResult{Files: len(found), Errors: []string{}}
	tx, err := l.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	put, err := tx.Prepare(`INSERT OR REPLACE INTO files VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	for _, f := range found {
		prev, known := old[f.path]
		delete(old, f.path)
		if known && prev == f {
			continue
		}
		if known {
			res.Changed++
		} else {
			res.Added++
		}
		if _, err := put.Exec(f.path, f.series, f.kind, f.number, f.size, f.mtime); err != nil {
			return nil, err
		}
	}
	for p, f := range old { // whatever is left was not seen on disk
		if _, bad := failed[f.series]; bad {
			res.Files++
			continue
		}
		if _, err := tx.Exec(`DELETE FROM files WHERE path = ?`, p); err != nil {
			return nil, err
		}
		res.Removed++
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	for name, e := range failed {
		log.Printf("scan: %s: %v", name, e)
		res.Errors = append(res.Errors, name)
	}
	res.Finished = time.Now()
	res.Millis = time.Since(start).Milliseconds()
	return res, nil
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
			files, err := walkSeries(root, e.Name())
			mu.Lock()
			defer mu.Unlock()
			found = append(found, files...)
			if err != nil {
				failed[e.Name()] = err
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
	filepath.WalkDir(filepath.Join(root, series), func(p string, d fs.DirEntry, err error) error {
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
		info, err := d.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) { // deleted meanwhile: simply gone
				fail(err)
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			fail(err)
			return nil
		}
		kind, number := classify(d.Name())
		out = append(out, file{filepath.ToSlash(rel), series, kind, number, info.Size(), info.ModTime().UnixNano()})
		return nil
	})
	return out, firstErr
}

func (l *Library) indexed() (map[string]file, error) {
	rows, err := l.db.Query(`SELECT path, series, kind, number, size, mtime FROM files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]file{}
	for rows.Next() {
		var f file
		if err := rows.Scan(&f.path, &f.series, &f.kind, &f.number, &f.size, &f.mtime); err != nil {
			return nil, err
		}
		out[f.path] = f
	}
	return out, rows.Err()
}

func (l *Library) Series() ([]Series, error) {
	rows, err := l.db.Query(`
		SELECT series, SUM(kind = 'volume'), SUM(kind = 'chapter'),
		       SUM(kind NOT IN ('volume', 'chapter')),
		       SUM(lower(path) LIKE '%.cbr'), SUM(size), MAX(mtime) / 1000000000
		FROM files GROUP BY series ORDER BY series COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Series{}
	for rows.Next() {
		var s Series
		if err := rows.Scan(&s.Name, &s.Volumes, &s.Chapters, &s.Others, &s.CBR, &s.Size, &s.Modified); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// coverFile picks the archive whose first page stands for the series: the
// first volume, else the first chapter, else the first name.
func (l *Library) coverFile(series string) (abs string, f file, err error) {
	err = l.db.QueryRow(`
		SELECT path, size, mtime FROM files WHERE series = ? AND lower(path) LIKE '%.cbz'
		ORDER BY CASE kind WHEN 'volume' THEN 0 WHEN 'chapter' THEN 1 WHEN 'backup' THEN 3 ELSE 2 END,
		         number, path LIMIT 1`, series).Scan(&f.path, &f.size, &f.mtime)
	// The path comes from the index, never from the request.
	return filepath.Join(l.root, filepath.FromSlash(f.path)), f, err
}

func (l *Library) scanAndLog() {
	r, err := l.Scan()
	if err != nil {
		log.Printf("scan: %v", err)
		return
	}
	log.Printf("scan: %d files in %d ms (%d new, %d changed, %d gone, %d unreadable series)",
		r.Files, r.Millis, r.Added, r.Changed, r.Removed, len(r.Errors))
}
