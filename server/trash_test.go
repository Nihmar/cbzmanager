package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
)

// trashFixture moves some files of ten bytes to the trash, one batch each.
func trashFixture(t *testing.T, names ...string) (a *App, dir string) {
	t.Helper()
	root := t.TempDir()
	a, dir = testApp(t, root), filepath.Join(root, "S")
	os.Mkdir(dir, 0o755)
	for i, n := range names {
		p := filepath.Join(dir, n)
		os.WriteFile(p, []byte("0123456789"), 0o644)
		if err := a.discard(int64(i+1), "removed", p, "", false); err != nil {
			t.Fatal(err)
		}
	}
	return a, dir
}

func trashNames(t *testing.T, a *App) (out []string) {
	t.Helper()
	rows, err := a.trashRows(`done = 1`)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := os.Stat(r.stored); err != nil {
			t.Error(err)
		}
		out = append(out, filepath.Base(r.path))
	}
	slices.Sort(out)
	return out
}

func TestTrashLimits(t *testing.T) {
	a, _ := trashFixture(t, "a.cbz", "b.cbz", "c.cbz")
	day := int64(24 * 60 * 60)
	a.db.Exec(`UPDATE trash SET time = ? WHERE path LIKE '%a.cbz'`, time.Now().Unix()-31*day)
	a.db.Exec(`UPDATE trash SET time = ? WHERE path LIKE '%b.cbz'`, time.Now().Unix()-29*day)
	a.update(func(s *Settings) { s.TrashDays = 0 })
	if err := a.tidyTrash(); err != nil || len(trashNames(t, a)) != 3 {
		t.Errorf("without limits everything stays: %v %v", trashNames(t, a), err)
	}
	a.update(func(s *Settings) { s.TrashDays = 30 })
	if err := a.tidyTrash(); err != nil || !slices.Equal(trashNames(t, a), []string{"b.cbz", "c.cbz"}) {
		t.Errorf("after 30 days: %v %v", trashNames(t, a), err)
	}
	a.db.Exec(`UPDATE trash SET size = 600 * 1024 * 1024`) // as if they were large
	a.update(func(s *Settings) { s.TrashGB = 1 })
	if err := a.tidyTrash(); err != nil || !slices.Equal(trashNames(t, a), []string{"c.cbz"}) {
		t.Errorf("only the newest fits: %v %v", trashNames(t, a), err)
	}
}

func TestRestoreOverAnotherFile(t *testing.T) {
	a, dir := trashFixture(t, "a.cbz", "b.cbz")
	p := filepath.Join(dir, "a.cbz")
	os.WriteFile(p, []byte("newer"), 0o644)
	rows, _ := a.trashRows(`path LIKE '%b.cbz'`)
	os.Remove(rows[0].stored)
	n, err := a.restore(`1`)
	if n != 1 || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("one is gone, the other must come back all the same: %d %v", n, err)
	}
	if read(t, p) != "0123456789" {
		t.Error("the original did not come back")
	}
	if rows, _ := a.trashRows(`reason = 'restored'`); len(rows) != 1 || read(t, rows[0].stored) != "newer" {
		t.Errorf("what was there must be in the trash: %+v", rows)
	}
	// The folder may be gone too.
	os.RemoveAll(dir)
	if n, _ := a.restore(`reason = 'restored'`); n != 1 || read(t, p) != "newer" {
		t.Errorf("restored %d", n)
	}
}

// The original of a renamed file takes its place. A file that was only removed
// keeps its own name: another one may have had it since.
func TestRestoreAfterRenaming(t *testing.T) {
	a, dir := trashFixture(t, "S - 0001.cbz")
	p := filepath.Join(dir, "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"a.gif": gifPage + "second"})
	second := read(t, p)
	writeCBZ(t, filepath.Join(dir, "new"), map[string]string{"a.gif": gifPage + "third"})
	data := []byte(read(t, filepath.Join(dir, "new")))
	if err := a.replace(2, "edit", p, "", data, false); err != nil {
		t.Fatal(err)
	}
	if err := a.ignore("copies", p, true); err != nil {
		t.Fatal(err)
	}
	to, err := a.rename(p, "S - 0009.cbz")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := a.restore(`batch = 2`); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if names, _ := archiveNames(dir); !slices.Equal(names, []string{"S - 0009.cbz"}) || read(t, to) != second {
		t.Errorf("%v", names)
	}
	if n, err := a.restore(`batch = 1`); n != 1 || err != nil || read(t, p) != "0123456789" || read(t, to) != second {
		t.Error("the removed file must come back under its own name", n, err)
	}
	var kept string
	if a.db.QueryRow(`SELECT path FROM ignored`).Scan(&kept); kept != to {
		t.Errorf("ignored: %s", kept)
	}
}

func TestPurge(t *testing.T) {
	a, _ := trashFixture(t, "a.cbz", "b.cbz")
	rows, _ := a.trashRows(`path LIKE '%a.cbz'`)
	os.Remove(rows[0].stored) // somebody emptied it by hand
	if n, err := a.purge(`1`); n != 2 || err != nil {
		t.Errorf("%d %v", n, err)
	}
	if g, err := a.trashGroups(); len(g) != 0 || err != nil {
		t.Errorf("%+v %v", g, err)
	}
}

func TestTrashFolders(t *testing.T) {
	a, dir := trashFixture(t)
	root := filepath.Dir(dir)
	if got := a.trashDirs(filepath.Join(dir, "x.cbz")); !slices.Equal(got, []string{filepath.Join(root, trashName), filepath.Join(dir, trashName)}) {
		t.Errorf("in a library: %v", got)
	}
	if got := a.trashDirs("/elsewhere/x.cbz"); !slices.Equal(got, []string{filepath.Join("/elsewhere", trashName)}) {
		t.Errorf("elsewhere: %v", got)
	}
	// When the library cannot hold a trash, for instance on another disk, the
	// folder of the file does.
	os.WriteFile(filepath.Join(root, trashName), nil, 0o644)
	p := filepath.Join(dir, "x.cbz")
	os.WriteFile(p, []byte("x"), 0o644)
	if err := a.discard(1, "removed", p, "", false); err != nil {
		t.Fatal(err)
	}
	if rows, _ := a.trashRows(`1`); len(rows) != 1 || !inside(filepath.Join(dir, trashName), rows[0].stored) {
		t.Errorf("%+v", rows)
	}
	if err := a.discard(1, "removed", dir, "", false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder must never be moved: %v", err)
	}
	if err := a.discard(1, "removed", p, "", false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
}

func TestTrashGroups(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	for _, n := range []string{"A/1.cbz", "A/2.cbz", "B/1.cbz"} {
		p := filepath.Join(root, n)
		writeCBZ(t, p, map[string]string{"1.gif": gifPage})
		batch := int64(1)
		if n == "A/2.cbz" {
			batch = 2
		}
		if err := a.discard(batch, "delete", p, "", false); err != nil {
			t.Fatal(err)
		}
	}
	g, err := a.trashGroups()
	if err != nil || len(g) != 2 || g[0].Batch != 1 || g[0].Files != 2 || g[0].Path != root || g[1].Path != filepath.Join(root, "A", "2.cbz") {
		t.Errorf("%+v %v", g, err)
	}
}

func TestRecoverWithoutANewFile(t *testing.T) {
	a, dir := trashFixture(t, "moved.cbz")
	a.db.Exec(`UPDATE trash SET done = 0`)
	still := filepath.Join(dir, "still.cbz") // the row was stored, the move never happened
	os.WriteFile(still, []byte("x"), 0o644)
	a.db.Exec(`INSERT INTO trash (batch, reason, path, stored, size, time, hash) VALUES (1, '', ?, ?, 1, 1, '')`, still, filepath.Join(dir, trashName, "x", "still.cbz"))
	if err := a.recover(); err != nil {
		t.Fatal(err)
	}
	if got := trashNames(t, a); !slices.Equal(got, []string{"moved.cbz"}) || read(t, still) != "x" {
		t.Errorf("%v", got)
	}
}

func TestPutBackNeverOverwrites(t *testing.T) {
	a, dir := trashFixture(t, "a.cbz")
	rows, _ := a.trashRows(`1`)
	p := filepath.Join(dir, "a.cbz")
	os.WriteFile(p, []byte("newer"), 0o644)
	if err := putBack(rows[0].stored, p); !errors.Is(err, fs.ErrExist) || read(t, p) != "newer" {
		t.Errorf("%v", err)
	}
}

// The interface sends back the number of a group as it got it.
func TestRestoreGroupFromThePage(t *testing.T) {
	a, dir := trashFixture(t)
	p := filepath.Join(dir, "a.cbz")
	os.WriteFile(p, []byte("x"), 0o644)
	c := newClient(t, a)
	c.do("POST", "trash", nil, fmt.Sprintf(`{"paths":[%q]}`, p), 200)
	g := c.do("GET", "trash", nil, "", 200)["groups"].([]any)[0].(map[string]any)
	batch, ok := g["batch"].(string)
	if !ok {
		t.Fatalf("%v loses its last digits in a browser", g["batch"])
	}
	c.do("POST", "trash/restore", with("batch", batch), "", 200)
	if _, err := os.Stat(p); err != nil {
		t.Error(err)
	}
}

// share plays a network disk whose answers cannot be trusted.
func share(t *testing.T, rename func(from, to string) error, remove func(p string) error) {
	t.Helper()
	r, d, m := osRename, osRemoveAll, shareMemory
	t.Cleanup(func() { osRename, osRemoveAll, shareMemory = r, d, m })
	osRename, osRemoveAll, shareMemory = rename, remove, 0
}

func TestMovedDespiteTheError(t *testing.T) {
	a, dir := trashFixture(t)
	p := filepath.Join(dir, "a.cbz")
	os.WriteFile(p, []byte("old"), 0o644)
	share(t, func(from, to string) error { return errors.Join(os.Rename(from, to), fs.ErrNotExist) }, os.RemoveAll)
	if err := a.discard(1, "removed", p, "", false); err != nil {
		t.Fatal(err)
	}
	if got := trashNames(t, a); !slices.Equal(got, []string{"a.cbz"}) {
		t.Errorf("not in the list: %v", got)
	}
	if n, err := a.restore(`1`); n != 1 || err != nil || read(t, p) != "old" {
		t.Errorf("restored %d %v", n, err)
	}
	if err := a.replace(2, "edit", p, "", []byte("new"), false); err != nil || read(t, p) != "new" {
		t.Errorf("replaced: %v", err)
	}
	if got := trashNames(t, a); !slices.Equal(got, []string{"a.cbz"}) {
		t.Errorf("the original: %v", got)
	}
	if to, err := a.rename(p, "b.cbz"); err != nil || read(t, to) != "new" {
		t.Errorf("renamed: %v", err)
	}
	if to, err := a.renameFolder(dir, "T"); err != nil || read(t, filepath.Join(to, "b.cbz")) != "new" {
		t.Errorf("folder: %v", err)
	}
}

func TestNotMoved(t *testing.T) {
	a, dir := trashFixture(t)
	p := filepath.Join(dir, "a.cbz")
	os.WriteFile(p, []byte("old"), 0o644)
	share(t, func(from, to string) error { return errors.New("host is down") }, os.RemoveAll)
	if err := a.discard(1, "removed", p, "", false); err == nil || read(t, p) != "old" {
		t.Errorf("%v", err)
	}
	if rows, _ := a.trashRows(`1`); len(rows) != 0 {
		t.Errorf("%+v", rows)
	}
}

// The share goes away during the move: the row must wait for it to come back.
func TestNobodyKnowsWhereItIs(t *testing.T) {
	a, dir := trashFixture(t)
	root := filepath.Dir(dir)
	p, away := filepath.Join(dir, "a.cbz"), t.TempDir()
	os.WriteFile(p, []byte("old"), 0o644)
	share(t, func(from, to string) error {
		return errors.Join(os.Rename(from, to), os.Rename(dir, filepath.Join(away, "S")),
			os.Rename(filepath.Join(root, trashName), filepath.Join(away, "T")), errors.New("host is down"))
	}, os.RemoveAll)
	if err := a.discard(1, "removed", p, "", false); err == nil {
		t.Error("no error")
	}
	if err := a.recover(); err != nil || len(trashNames(t, a)) != 0 {
		t.Errorf("settled without the share: %v", err)
	}
	os.Rename(filepath.Join(away, "S"), dir)
	os.Rename(filepath.Join(away, "T"), filepath.Join(root, trashName))
	if err := a.recover(); err != nil {
		t.Fatal(err)
	}
	if got := trashNames(t, a); !slices.Equal(got, []string{"a.cbz"}) {
		t.Errorf("%v", got)
	}
}

func TestPurgeOnlySaysSo(t *testing.T) {
	a, _ := trashFixture(t, "a.cbz")
	share(t, os.Rename, func(string) error { return nil })
	if n, err := a.purge(`1`); n != 0 || err == nil {
		t.Errorf("%d %v", n, err)
	}
	if got := trashNames(t, a); !slices.Equal(got, []string{"a.cbz"}) {
		t.Errorf("lost: %v", got)
	}
	osRemoveAll = os.RemoveAll
	if n, err := a.purge(`1`); n != 1 || err != nil {
		t.Errorf("%d %v", n, err)
	}
}

func TestStatusCountsTheTrash(t *testing.T) {
	a, _ := trashFixture(t, "a.cbz", "b.cbz")
	n := func() any {
		v, err := a.status()
		if err != nil {
			t.Fatal(err)
		}
		return v.(map[string]any)["trash"]
	}
	groups, _ := a.trashGroups()
	if n() != len(groups) || len(groups) == 0 {
		t.Errorf("%v of %d", n(), len(groups))
	}
	before := a.changes.Load()
	a.purge(`1`)
	if n() != 0 || a.changes.Load() == before {
		t.Errorf("%v after emptying it", n())
	}
}

// Files deleted for good at the same time share the folder of the trash, which
// each of them removes when it looks empty.
func TestTrashFolderIsShared(t *testing.T) {
	trash := filepath.Join(t.TempDir(), trashName)
	var wg sync.WaitGroup
	for n := range 4 {
		wg.Go(func() {
			for range 3000 {
				stored := filepath.Join(trash, strconv.Itoa(n), "1.cbz")
				if err := makeRoom(stored); err != nil {
					t.Error(err)
					return
				}
				removeEmpty(stored)
			}
		})
	}
	wg.Wait()
}
