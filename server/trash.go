package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Originals are never overwritten. They are renamed into a hidden folder on
// the same disk, so moving one is instant and cannot fail half way, and the new
// file is written only after that. The row in the trash table is stored before
// the first step; whatever a crash leaves is settled by recover().

const trashName = ".cbzmanager-trash"

const trashSchema = `
CREATE TABLE IF NOT EXISTS trash (
  id INTEGER PRIMARY KEY, batch INTEGER NOT NULL, reason TEXT NOT NULL,
  path TEXT NOT NULL, stored TEXT NOT NULL, size INTEGER NOT NULL, time INTEGER NOT NULL,
  hash TEXT NOT NULL,  -- of the file written in its place, '' when it was only removed
  done INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS trash_batch ON trash(batch);
-- New files being written; a row that survives a crash marks a partial one.
CREATE TABLE IF NOT EXISTS writes (path TEXT PRIMARY KEY, size INTEGER NOT NULL, hash TEXT NOT NULL);`

var errChanged = userError("changed")

// The disk is reached through these, so that tests can play a share that says
// one thing and does another.
var (
	osRename    = os.Rename
	osRemoveAll = os.RemoveAll
	// Linux believes what it knows about a file of a share for a second.
	shareMemory = 1500 * time.Millisecond
)

// move renames a file or a folder. A share may answer with an error after doing
// what it was asked, when the connection drops in between: what counts is where
// the file is.
func move(from, to string) error {
	err := osRename(from, to)
	if err == nil || errors.Is(err, syscall.EXDEV) || errors.Is(err, fs.ErrPermission) {
		return err
	}
	time.Sleep(shareMemory)
	if _, e := os.Lstat(from); errors.Is(e, fs.ErrNotExist) {
		if _, e := os.Lstat(to); e == nil {
			return nil
		}
	}
	return err
}

// lock serialises everything that reads and then rewrites one archive.
func (a *App) lock(path string) (unlock func()) {
	m, _ := a.locks.LoadOrStore(path, &sync.Mutex{})
	m.(*sync.Mutex).Lock()
	return m.(*sync.Mutex).Unlock
}

func checkEtag(path, etag string) (fs.FileInfo, error) {
	st, err := os.Stat(path)
	if err == nil && etag != "" && etagOf(st) != etag {
		err = errChanged
	}
	return st, err
}

// replace puts data in the place of the archive read as etag; the original
// goes to the trash, or away for good.
func (a *App) replace(batch int64, reason, path, etag string, data []byte, permanent bool) error {
	defer a.lock(path)()
	st, err := checkEtag(path, etag)
	if err != nil {
		return err
	}
	tried := -1 // pages that conversion left as they are
	a.db.QueryRow(`SELECT pages - webp FROM info WHERE path = ? AND tried`, path).Scan(&tried)
	hash := sha256.Sum256(data)
	id, stored, err := a.stash(batch, reason, path, st.Size(), hex.EncodeToString(hash[:]))
	if err != nil {
		return err
	}
	if err := writeNew(path, data); err != nil {
		if back := putBack(stored, path); back != nil {
			return fmt.Errorf("%w; the original is safe in %s: %v", err, stored, back)
		}
		a.db.Exec(`DELETE FROM trash WHERE id = ?`, id)
		return err
	}
	os.Chmod(path, st.Mode().Perm()) // best effort: many shares have no modes
	a.settle(id, permanent)
	a.touch(path)
	if _, err := a.db.Exec(`UPDATE info SET tried = 1 WHERE path = ? AND pages - webp <= ?`, path, tried); err != nil {
		log.Printf("index %s: %v", path, err)
	}
	return nil
}

// create writes an archive that does not exist yet.
func (a *App) create(path string, data []byte) error {
	defer a.lock(path)()
	if _, err := os.Lstat(path); err == nil {
		return fs.ErrExist
	}
	hash := sha256.Sum256(data)
	if _, err := a.db.Exec(`INSERT OR REPLACE INTO writes VALUES (?, ?, ?)`, path, len(data), hex.EncodeToString(hash[:])); err != nil {
		return err
	}
	err := writeNew(path, data)
	if _, e := a.db.Exec(`DELETE FROM writes WHERE path = ?`, path); err == nil {
		err = e
	}
	a.touch(path)
	return err
}

// dropPartial moves new files that a crash left half written to the trash.
func (a *App) dropPartial() error {
	rows, err := a.db.Query(`SELECT path, size, hash FROM writes`)
	if err != nil {
		return err
	}
	type partial struct {
		path, hash string
		size       int64
	}
	var all []partial
	for rows.Next() {
		var p partial
		if err := rows.Scan(&p.path, &p.size, &p.hash); err != nil {
			rows.Close()
			return err
		}
		all = append(all, p)
	}
	rows.Close()
	for _, p := range all {
		if _, err := os.Stat(filepath.Dir(p.path)); err != nil {
			continue // not mounted: wait
		}
		var want [32]byte
		hex.Decode(want[:], []byte(p.hash))
		if st, err := os.Stat(p.path); err == nil && st.Size() <= p.size && sameContent(p.path, want) != nil {
			if err := a.discard(newBatch(), "interrupted", p.path, "", false); err != nil {
				log.Printf("trash: %v", err)
				continue
			}
		}
		if _, err := a.db.Exec(`DELETE FROM writes WHERE path = ?`, p.path); err != nil {
			return err
		}
	}
	return rows.Err()
}

// discard moves a file to the trash, or deletes it when permanent.
func (a *App) discard(batch int64, reason, path, etag string, permanent bool) error {
	defer a.lock(path)()
	st, err := checkEtag(path, etag)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fs.ErrNotExist
	}
	id, _, err := a.stash(batch, reason, path, st.Size(), "")
	if err != nil {
		return err
	}
	a.settle(id, permanent)
	a.touch(path)
	return nil
}

// settle ends a change of a file. If a job made it, the file counts as done in
// the same step: a job that starts again must not, say, delete page 1 twice.
func (a *App) settle(id int64, permanent bool) {
	tx, err := a.db.Begin()
	if err == nil {
		defer tx.Rollback()
		_, err = tx.Exec(`UPDATE job_items SET state = 'ok', result = '{}' WHERE state = ''
			AND (job, path) IN (SELECT batch, path FROM trash WHERE id = ? AND hash <> '')`, id)
	}
	if err == nil {
		_, err = tx.Exec(`UPDATE trash SET done = 1 WHERE id = ?`, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err == nil && permanent {
		_, err = a.purge(`id = ?`, id)
	}
	if err != nil {
		log.Printf("trash: %v", err) // the file stays in the trash: nothing is lost
	}
}

// stash records and performs the move of path into the trash.
func (a *App) stash(batch int64, reason, path string, size int64, hash string) (id int64, stored string, err error) {
	name := strconv.FormatInt(time.Now().UnixNano(), 36)
	for _, dir := range a.trashDirs(path) {
		stored = filepath.Join(dir, name, filepath.Base(path))
		if err = makeRoom(stored); err != nil {
			continue
		}
		var r sql.Result
		r, err = a.db.Exec(`INSERT INTO trash (batch, reason, path, stored, size, time, hash) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			batch, reason, path, stored, size, time.Now().Unix(), hash)
		if err != nil {
			return 0, "", err
		}
		id, _ = r.LastInsertId()
		if err = move(path, stored); err == nil {
			return id, stored, nil
		}
		if _, e := os.Lstat(path); e != nil {
			return 0, "", err // nobody can say where it is now: the row stays, for recover
		}
		a.db.Exec(`DELETE FROM trash WHERE id = ?`, id)
		removeEmpty(stored)
	}
	return 0, "", err
}

// trashDirs says where a file can go: the library, or its own folder when it is
// in none or lies on another disk.
func (a *App) trashDirs(path string) []string {
	own := filepath.Join(filepath.Dir(path), trashName)
	for _, l := range a.Settings().Libraries {
		if inside(l, path) {
			return []string{filepath.Join(l, trashName), own}
		}
	}
	return []string{own}
}

// trashFolder is held while the folder all trashed files share is made or
// removed: it would otherwise go away under a file that is about to move there.
var trashFolder sync.Mutex

// makeRoom creates the folder a trashed file goes into.
func makeRoom(stored string) error {
	trashFolder.Lock()
	defer trashFolder.Unlock()
	return os.MkdirAll(filepath.Dir(stored), 0o755)
}

// removeEmpty drops the folders around a trashed file once they hold nothing. It
// tells whether the file is really gone: its folder, which held nothing else,
// cannot be removed while it is there.
func removeEmpty(stored string) bool {
	if err := os.Remove(filepath.Dir(stored)); err == nil || errors.Is(err, fs.ErrNotExist) {
		trashFolder.Lock()
		defer trashFolder.Unlock()
		os.Remove(filepath.Dir(filepath.Dir(stored)))
		return true
	}
	time.Sleep(shareMemory)
	_, err := os.Lstat(stored)
	return errors.Is(err, fs.ErrNotExist)
}

// putBack never overwrites: the caller holds the lock on path.
func putBack(stored, path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fs.ErrExist
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := move(stored, path); err != nil {
		return err
	}
	removeEmpty(stored)
	return nil
}

type trashed struct {
	id                         int64
	path, stored, hash, reason string
}

func (a *App) trashRows(where string, args ...any) ([]trashed, error) {
	rows, err := a.db.Query(`SELECT id, path, stored, hash, reason FROM trash WHERE `+where+` ORDER BY id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []trashed
	for rows.Next() {
		var t trashed
		if err := rows.Scan(&t.id, &t.path, &t.stored, &t.hash, &t.reason); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// recover settles what was interrupted: the new file is kept if it is whole,
// otherwise the original returns. Rows whose disk is not mounted wait.
func (a *App) recover() error {
	rows, err := a.trashRows(`done = 0`)
	for _, t := range rows {
		func() {
			defer a.lock(t.path)()
			var open bool // still unfinished now that the lock is ours?
			if a.db.QueryRow(`SELECT done = 0 FROM trash WHERE id = ?`, t.id).Scan(&open) != nil || !open {
				return
			}
			_, storedErr := os.Lstat(t.stored)
			st, pathErr := os.Lstat(t.path)
			switch {
			case errors.Is(storedErr, fs.ErrNotExist) && pathErr == nil: // it never moved
				a.db.Exec(`DELETE FROM trash WHERE id = ?`, t.id)
				removeEmpty(t.stored)
			case storedErr != nil: // neither is there: try again later
				return
			case t.hash == "":
				a.settle(t.id, false)
			default:
				var want [32]byte
				hex.Decode(want[:], []byte(t.hash))
				if pathErr == nil && sameContent(t.path, want) == nil {
					a.settle(t.id, false)
					break
				}
				// Most likely our own half-written file, but somebody may have
				// put another one here since: it goes to the trash as well.
				if pathErr == nil {
					id, _, err := a.stash(newBatch(), "interrupted", t.path, st.Size(), "")
					if err != nil {
						log.Printf("trash: %v", err)
						return
					}
					a.settle(id, false)
				}
				if err := putBack(t.stored, t.path); err != nil {
					log.Printf("trash: %v", err)
					return
				}
				a.db.Exec(`DELETE FROM trash WHERE id = ?`, t.id)
				log.Printf("restored %s after an interrupted write", t.path)
			}
			a.touch(t.path)
		}()
	}
	return err
}

// restore brings files back, newest change first, so that a file changed twice
// ends at its oldest selected version. What is in their place goes to the trash.
func (a *App) restore(where string, args ...any) (n int, err error) {
	rows, err := a.trashRows(`done = 1 AND `+where, args...)
	batch := newBatch()
	for _, t := range rows {
		if _, e := os.Lstat(t.stored); e != nil {
			err = errors.Join(err, e)
			continue
		}
		if e := a.discard(batch, "restored", t.path, "", false); e != nil && !errors.Is(e, fs.ErrNotExist) {
			err = errors.Join(err, e)
			continue
		}
		unlock := a.lock(t.path)
		e := putBack(t.stored, t.path)
		if e == nil {
			_, e = a.db.Exec(`DELETE FROM trash WHERE id = ?`, t.id)
			n++
		}
		unlock()
		err = errors.Join(err, e)
		a.touch(t.path)
	}
	return n, err
}

// newBatch groups files changed outside a job; job numbers are positive.
func newBatch() int64 { return -time.Now().UnixNano() }

// purge deletes trashed files for good.
func (a *App) purge(where string, args ...any) (n int, err error) {
	rows, err := a.trashRows(`done = 1 AND `+where, args...)
	for _, t := range rows {
		_, e := os.Lstat(t.stored)
		if e == nil {
			e = osRemoveAll(t.stored) // a file or a whole folder
		}
		if e == nil && !removeEmpty(t.stored) {
			e = &fs.PathError{Op: "remove", Path: t.stored, Err: errors.New("still there")}
		}
		if errors.Is(e, fs.ErrNotExist) {
			// Gone already, unless the whole disk is missing.
			if _, e = os.Stat(filepath.Dir(filepath.Dir(filepath.Dir(t.stored)))); errors.Is(e, fs.ErrNotExist) {
				err = errors.Join(err, e)
				continue
			}
		}
		if e != nil {
			err = errors.Join(err, e)
			continue
		}
		if _, e := a.db.Exec(`DELETE FROM trash WHERE id = ?`, t.id); e != nil {
			return n, errors.Join(err, e)
		}
		n++
	}
	if n > 0 {
		a.changes.Add(1) // the menu says how much is in the trash
	}
	return n, err
}

// tidyTrash applies the age and size limits, oldest first.
func (a *App) tidyTrash() error {
	s := a.Settings()
	var err error
	if s.TrashDays > 0 {
		_, err = a.purge(`time < ?`, time.Now().AddDate(0, 0, -s.TrashDays).Unix())
	}
	if s.TrashGB > 0 {
		_, e := a.purge(`id IN (SELECT id FROM (SELECT id, SUM(size) OVER (ORDER BY id DESC) AS total FROM trash WHERE done = 1) WHERE total > ?)`,
			int64(s.TrashGB)<<30)
		err = errors.Join(err, e)
	}
	return err
}

// TrashGroup is what one job or action moved to the trash.
type TrashGroup struct {
	Batch  int64  `json:"batch,string"` // too long for a number of JavaScript
	Reason string `json:"reason"`
	Files  int    `json:"files"`
	Size   int64  `json:"size"`
	Time   int64  `json:"time"`
	Path   string `json:"path"` // the file, or the folder they come from
}

func (a *App) trashGroups() ([]TrashGroup, error) {
	rows, err := a.db.Query(`SELECT batch, MIN(reason), COUNT(*), SUM(size), MAX(time), MIN(path), MAX(path)
		FROM trash WHERE done = 1 GROUP BY batch ORDER BY MAX(id) DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrashGroup{}
	for rows.Next() {
		var g TrashGroup
		var last string
		if err := rows.Scan(&g.Batch, &g.Reason, &g.Files, &g.Size, &g.Time, &g.Path, &last); err != nil {
			return nil, err
		}
		if g.Files > 1 { // first and last in order: their common folder holds all
			for g.Path = filepath.Dir(g.Path); !inside(g.Path, last); {
				g.Path = filepath.Dir(g.Path)
			}
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// rename gives an archive a new name in the same folder.
func (a *App) rename(path, name string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), filepath.Ext(name)) {
		return "", userError("badname")
	}
	defer a.lock(path)()
	target := filepath.Join(filepath.Dir(path), name)
	if target == path {
		return path, nil
	}
	if to, err := os.Lstat(target); err == nil {
		// On a case-insensitive share only the case may be changing.
		if from, err := os.Lstat(path); err != nil || !os.SameFile(from, to) {
			return "", fs.ErrExist
		}
	}
	if err := move(path, target); err != nil {
		return "", err
	}
	// The contents are the same: keep what is known about them, the edits that
	// were not saved yet and the place in the book.
	for _, table := range []string{"info", "thumbs", "signs", "edits", "pictures", "reading"} {
		if _, err := a.db.Exec(`UPDATE OR REPLACE `+table+` SET path = ? WHERE path = ?`, target, path); err != nil {
			return "", err
		}
	}
	// So do its earlier versions in the trash, what the user chose to ignore and
	// the merge that made it, or undoing would leave it beside what comes back.
	// A file that was only removed is another one, and a renaming keeps the old
	// names to go back to.
	for _, q := range []string{
		`UPDATE trash SET path = ?1 WHERE path = ?2 AND hash <> ''`,
		`UPDATE OR REPLACE ignored SET path = ?1 WHERE path = ?2`,
		`UPDATE job_items SET path = ?1 WHERE path = ?2 AND job IN (SELECT id FROM jobs WHERE kind = 'merge')`,
	} {
		if _, err := a.db.Exec(q, target, path); err != nil {
			return "", err
		}
	}
	a.touch(path)
	a.touch(target)
	return target, nil
}
