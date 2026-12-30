package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRenameWholeFolder(t *testing.T) {
	a, dir, _ := mergeFixture(t)
	c := newClient(t, a)
	startLanes(t, a)
	a.Scan()
	merged := c.do("POST", "merge", nil, fmt.Sprintf(`{"dir":%q,"series":"S","chapters":["S - 0001.cbz","S - 0002.cbz"],"sizes":[2]}`, dir), 200)["id"].(float64)
	waitJob(t, a, int64(merged))
	a.db.Exec(`INSERT INTO directions VALUES (?, 'ltr', '')`, dir)
	c.do("PUT", "reading", with("path", filepath.Join(dir, "S - 0003.cbz")), `{"page":1,"pages":2}`, 204)
	near := dir + "2" // begins with the same letters, but is another series
	writeCBZ(t, filepath.Join(near, "S2 - 0001.cbz"), map[string]string{"a.gif": gifPage})
	a.Scan()

	rename := func(p, name string, want int) map[string]any {
		t.Helper()
		return c.do("POST", "rename", nil, fmt.Sprintf(`{"path":%q,"name":%q}`, p, name), want)
	}
	for _, bad := range []string{"", ".x", "a/b", " x", ".."} {
		rename(dir, bad, 400)
	}
	rename(dir, "S2", 409)
	rename(filepath.Dir(dir), "x", 403) // the library itself
	target := rename(dir, "É <uno> & \"due\"", 200)["path"].(string)
	if v := rename(target, filepath.Base(target), 200); v["path"] != target {
		t.Errorf("%v", v)
	}

	series, _ := a.Series()
	if len(series) != 2 || series[0].Path != near && series[1].Path != near {
		t.Errorf("%v", series)
	}
	if r, _ := a.Scan(); r.Added+r.Removed+r.Changed != 0 {
		t.Errorf("the index did not follow: %+v", r)
	}
	if d, _ := a.direction(target); d.Chosen != "ltr" {
		t.Error("the direction was lost")
	}
	var page int
	if a.db.QueryRow(`SELECT page FROM reading WHERE path = ?`, filepath.Join(target, "S - 0003.cbz")).Scan(&page); page != 1 {
		t.Error("the place in the book was lost")
	}
	// The chapters merged before return to the new place, and the volume leaves.
	c.do("POST", "trash/restore", with("batch", fmt.Sprint(merged)), "", 200)
	if l, _ := archiveNames(target); len(l) != 6 {
		t.Errorf("%v", l)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("the old folder is back")
	}
}

func TestTrashWholeFolder(t *testing.T) {
	a, dir, plan := mergeFixture(t)
	c := newClient(t, a)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	writeCBZ(t, filepath.Join(dir, "Specials", "S - 0007.cbz"), map[string]string{"a.gif": gifPage})
	a.Scan()
	del := func(p string, want int) map[string]any {
		t.Helper()
		return c.do("DELETE", "folder", with("path", p), "", want)
	}
	del(filepath.Dir(dir), 403)
	del(filepath.Join(dir, "S - 0001.cbz"), 403)
	del(filepath.Join(dir, "none"), 404)
	outside := t.TempDir()
	a.allow = append(a.allow, outside)
	os.Mkdir(filepath.Join(outside, "x"), 0o755)
	del(filepath.Join(outside, "x"), 403) // may be read, but is not of the library

	id, err := a.queueMerge(dir, plan, 0)
	if err != nil {
		t.Fatal(err)
	}
	if v := del(dir, 400); v["error"] != "busy" {
		t.Errorf("%v", v)
	}
	a.control(id, "cancel")
	a.db.Exec(`INSERT INTO trash VALUES (99, 1, 'x', 'y', ?, 1, 1, '', 1)`, filepath.Join(dir, trashName, "1", "y"))
	if v := del(dir, 400); v["error"] != "holdstrash" {
		t.Errorf("%v", v)
	}
	a.db.Exec(`DELETE FROM trash`)

	del(dir, 204)
	if s, _ := a.Series(); len(s) != 0 {
		t.Errorf("%v", s)
	}
	g, _ := a.trashGroups()
	if len(g) != 1 || g[0].Path != dir || g[0].Reason != "folder" || g[0].Size < 100 {
		t.Fatalf("%+v", g)
	}
	batch := with("batch", fmt.Sprint(g[0].Batch))
	os.Mkdir(dir, 0o755) // somebody made a new one: it is not touched
	c.do("POST", "trash/restore", batch, "", 409)
	os.Remove(dir)
	c.do("POST", "trash/restore", batch, "", 200)
	if s, _ := a.Series(); len(s) != 1 || s[0].Chapters != 7 {
		t.Errorf("%+v", s)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Error(err)
	}

	del(dir, 204)
	c.do("DELETE", "trash", with("all", "1"), "", 200)
	if l, _ := os.ReadDir(filepath.Dir(dir)); len(l) != 0 {
		t.Errorf("something is left: %v", l)
	}
}
