package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	_ "modernc.org/sqlite"
)

// The index tables can always be rebuilt from the disk, so a change to their
// shape drops them. Everything else in the database must be migrated.
const indexVersion = 3

const dropIndex = `DROP TABLE IF EXISTS files; DROP TABLE IF EXISTS covers;
DROP TABLE IF EXISTS info; DROP TABLE IF EXISTS thumbs;`

const schema = `
CREATE TABLE IF NOT EXISTS files (
  path   TEXT PRIMARY KEY,
  root   TEXT NOT NULL,    -- the library it belongs to
  series TEXT NOT NULL,    -- first folder below root, full path
  kind   TEXT NOT NULL,
  number INTEGER NOT NULL,
  size   INTEGER NOT NULL,
  mtime  INTEGER NOT NULL  -- unix nanoseconds
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS files_series ON files(series, kind, number);
-- What is known about an archive; valid while etag matches the file on disk.
CREATE TABLE IF NOT EXISTS info (
  path TEXT PRIMARY KEY, dir TEXT NOT NULL, etag TEXT NOT NULL,
  pages INTEGER NOT NULL, webp INTEGER NOT NULL, comicinfo INTEGER NOT NULL,
  wide  INTEGER NOT NULL DEFAULT -1, -- first page is a flat jacket; -1 unknown
  cover INTEGER NOT NULL DEFAULT -1, -- not used any more
  depth TEXT NOT NULL DEFAULT '',    -- '', 'quick' or 'deep'
  problems TEXT NOT NULL DEFAULT '[]'
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS info_dir ON info(dir);
CREATE TABLE IF NOT EXISTS thumbs (
  path TEXT NOT NULL, page INTEGER NOT NULL, -- -1: cover, cropped to the front
  etag TEXT NOT NULL, jpeg BLOB NOT NULL, PRIMARY KEY (path, page)
);
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`

// Settings are what the user can change from the browser.
type Settings struct {
	Libraries []string `json:"libraries"`
	Recent    []string `json:"recent"` // single folders opened lately
	Cores     int      `json:"cores"`
	MemoryMB  int      `json:"memoryMB"`
	Rescan    int      `json:"rescan"` // minutes between scans, 0 = never
	Quality   int      `json:"quality"`
	PerVolume int      `json:"perVolume"`
	TrashDays int      `json:"trashDays"` // 0 = keep for ever
	TrashGB   int      `json:"trashGB"`   // 0 = no limit
	NightFrom int      `json:"nightFrom"` // hours in which unattended jobs run
	NightTo   int      `json:"nightTo"`

	NightCheck  bool `json:"nightCheck"`  // read the files never checked completely
	NightCovers bool `json:"nightCovers"` // look for volume covers among the chapters
}

func defaultSettings() Settings {
	return Settings{Cores: min(runtime.NumCPU(), 8), MemoryMB: 2048, Rescan: 30, Quality: 75, PerVolume: 7,
		TrashDays: 30, NightFrom: 1, NightTo: 7, NightCheck: true, NightCovers: true}
}

func (s *Settings) clean() {
	s.Cores = max(1, min(s.Cores, runtime.NumCPU()))
	s.MemoryMB = max(256, s.MemoryMB)
	s.Rescan = max(0, s.Rescan)
	s.Quality = max(1, min(s.Quality, 100))
	s.PerVolume = max(1, s.PerVolume)
	s.TrashDays, s.TrashGB = max(0, s.TrashDays), max(0, s.TrashGB)
	s.NightFrom, s.NightTo = max(0, min(s.NightFrom, 23)), max(0, min(s.NightTo, 23))
}

// App is the whole server: index, settings and the limits every job respects.
type App struct {
	db      *sql.DB
	dataDir string
	allow   []string // folders that may be opened besides the libraries

	mu       sync.Mutex
	settings Settings
	scanning bool
	last     *ScanResult
	lastErr  string

	cpu, mem *gate        // cores in use; bytes held by archives being built
	changes  atomic.Int64 // grows whenever files on disk changed
	rev      atomic.Int64 // grows whenever a job moved

	release func() // gives up the lock on the data folder
	web     *internet
	locks   sync.Map // path -> *sync.Mutex
	widths  sync.Map // path and etag -> width of its pages, see version
	running map[int64]*live
	wake    map[string]chan struct{} // one per lane
}

func openApp(dataDir string, allow []string) (*App, error) {
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dataDir, "index.db"))+
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	a := &App{db: db, dataDir: dataDir, settings: defaultSettings(), cpu: newGate(1), mem: newGate(1),
		web: newInternet(), running: map[int64]*live{}, wake: map[string]chan struct{}{"user": make(chan struct{}, 1), "night": make(chan struct{}, 1)}}
	if err := a.prepare(allow); err != nil {
		db.Close()
		return nil, err
	}
	return a, nil
}

func (a *App) close() {
	if a.release != nil {
		a.release()
	}
	a.db.Close()
}

func (a *App) prepare(allow []string) error {
	var v int
	if err := a.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v != indexVersion {
		if _, err := a.db.Exec(dropIndex + fmt.Sprintf(`PRAGMA user_version = %d`, indexVersion)); err != nil {
			return err
		}
	}
	if _, err := a.db.Exec(schema + trashSchema + jobSchema + editSchema + nightSchema + healthSchema + readingSchema + directionSchema + copiesSchema + alikeSchema); err != nil {
		return err
	}
	// Whether converting to WebP was tried. Newer than the first databases: a higher indexVersion would throw away days
	// of validation.
	var has bool
	if err := a.db.QueryRow(`SELECT COUNT(*) > 0 FROM pragma_table_info('info') WHERE name = 'tried'`).Scan(&has); err != nil {
		return err
	} else if !has {
		if _, err := a.db.Exec(`ALTER TABLE info ADD COLUMN tried INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	for _, d := range allow {
		d, err := filepath.Abs(d)
		if err != nil {
			return err
		}
		a.allow = append(a.allow, d)
	}
	var js string
	err := a.db.QueryRow(`SELECT value FROM meta WHERE key = 'settings'`).Scan(&js)
	if err == nil {
		err = json.Unmarshal([]byte(js), &a.settings)
	} else if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	a.apply()
	return err
}

func (a *App) Settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.settings
	s.Libraries, s.Recent = slices.Clone(s.Libraries), slices.Clone(s.Recent)
	return s
}

// update changes the settings under the lock and stores them.
func (a *App) update(change func(*Settings)) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	change(&a.settings)
	a.settings.clean()
	js, err := json.Marshal(a.settings)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT OR REPLACE INTO meta VALUES ('settings', ?)`, string(js))
	a.apply()
	return err
}

func (a *App) apply() {
	a.settings.clean()
	a.cpu.resize(int64(a.settings.Cores))
	a.mem.resize(int64(a.settings.MemoryMB) << 20)
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(int64(a.settings.MemoryMB+512) << 20)
	}
}

func (a *App) addLibrary(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if slices.Contains(a.Settings().Libraries, dir) {
		return nil // its disk may not be mounted yet
	}
	if st, err := os.Stat(dir); err != nil {
		return err
	} else if !st.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if inside(dir, a.dataDir) {
		return errors.New("the data folder must be outside the library")
	}
	// The index has one row per file: two libraries would fight over it.
	if slices.ContainsFunc(a.Settings().Libraries, func(l string) bool { return inside(l, dir) || inside(dir, l) }) {
		return userError("nestedlibrary")
	}
	return a.update(func(s *Settings) { s.Libraries = append(s.Libraries, dir) })
}

func (a *App) removeLibrary(dir string) error {
	if err := a.update(func(s *Settings) {
		s.Libraries = slices.DeleteFunc(s.Libraries, func(l string) bool { return l == dir })
	}); err != nil {
		return err
	}
	_, err := a.db.Exec(`DELETE FROM files WHERE root = ?`, dir)
	a.changes.Add(1)
	return err
}

// inside reports whether p is root or lies below it.
func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && filepath.IsLocal(rel)
}

var errForbidden = errors.New("outside the allowed folders")

// resolve checks a path that came from the browser: it must lie in a library
// or an allowed folder, also after following links, and may not be hidden.
func (a *App) resolve(p string) (string, error) {
	if !filepath.IsAbs(p) {
		return "", errForbidden
	}
	p = filepath.Clean(p)
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fs.ErrNotExist
		}
		return "", err
	}
	for _, root := range append(a.Settings().Libraries, append(a.allow, a.uploads())...) {
		if !inside(root, p) {
			continue
		}
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil || !inside(realRoot, real) {
			continue
		}
		rel, _ := filepath.Rel(root, p)
		realRel, _ := filepath.Rel(realRoot, real)
		if hidden(rel) || hidden(realRel) {
			continue
		}
		return p, nil
	}
	return "", errForbidden
}

func hidden(rel string) bool {
	return rel != "." && slices.ContainsFunc(strings.Split(rel, string(filepath.Separator)),
		func(s string) bool { return strings.HasPrefix(s, ".") })
}

// uploads is where files sent from the browser are kept.
func (a *App) uploads() string { return filepath.Join(a.dataDir, "uploads") }

// gate limits how much of something is in use. A request larger than the limit
// is let through once nothing else is running.
type gate struct {
	mu          sync.Mutex
	cond        *sync.Cond
	used, limit int64
}

func newGate(limit int64) *gate {
	g := &gate{limit: limit}
	g.cond = sync.NewCond(&g.mu)
	return g
}

func (g *gate) resize(limit int64) {
	g.mu.Lock()
	g.limit = limit
	g.mu.Unlock()
	g.cond.Broadcast()
}

func (g *gate) acquire(n int64) (release func()) {
	g.mu.Lock()
	for g.used > 0 && g.used+n > g.limit {
		g.cond.Wait()
	}
	g.used += n
	g.mu.Unlock()
	return func() {
		g.mu.Lock()
		g.used -= n
		g.mu.Unlock()
		g.cond.Broadcast()
	}
}

func (g *gate) inUse() (used, limit int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.used, g.limit
}
