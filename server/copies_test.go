package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copiesFixture is a series where a notice closes every chapter, the first page
// opens two of them and chapter 3 is there twice.
func copiesFixture(t *testing.T) (*App, string) {
	root := t.TempDir()
	dir := filepath.Join(root, "S")
	page := func(s string) string { return gifPage + s }
	writeCBZ(t, filepath.Join(dir, "S - 0001.cbz"), map[string]string{"1.gif": page("logo"), "2.gif": page("a"), "3.gif": page("notice")})
	writeCBZ(t, filepath.Join(dir, "S - 0002.cbz"), map[string]string{"1.gif": page("logo"), "2.gif": page("b"), "3.gif": page("notice"), "4.gif": page("notice")})
	writeCBZ(t, filepath.Join(dir, "S - 0003.cbz"), map[string]string{"1.gif": page("c"), "2.gif": page("d")})
	writeCBZ(t, filepath.Join(dir, "S - 0003_0001.cbz"), map[string]string{"x1.gif": page("c"), "x2.gif": page("d")})
	writeCBZ(t, filepath.Join(dir, "S - 0004_OLD.cbz"), map[string]string{"1.gif": page("c")})
	writeCBZ(t, filepath.Join(root, "T", "T - 0001.cbz"), map[string]string{"1.gif": page("logo"), "e1.gif": "", "e2.gif": ""})
	os.WriteFile(filepath.Join(dir, "S - 0005.cbz"), []byte("broken"), 0o644)
	a := testApp(t, root)
	mustScan(t, a)
	return a, dir
}

func groupsOf(c *Copies) string {
	var out []string
	for _, g := range c.Groups {
		s := ""
		for _, at := range g.At {
			s += fmt.Sprintf(" %s:%d", strings.TrimSuffix(strings.TrimPrefix(c.Files[at[0]].Name, "S - "), ".cbz"), at[1]+1)
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func TestPageCopies(t *testing.T) {
	a, dir := copiesFixture(t)
	c, err := a.pageCopies(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := groupsOf(c); got != " 0001:3 0002:3 0002:4, 0001:1 0002:1, 0003:1 0003_0001:1, 0003:2 0003_0001:2" {
		t.Error(got)
	}
	if c, err := a.pageCopies(filepath.Join(filepath.Dir(dir), "T")); err != nil || len(c.Groups) != 0 {
		t.Errorf("another series: %+v %v", c, err)
	}
	list, _ := a.Series()
	if list[0].Copies+list[1].Copies != 5 {
		t.Errorf("%+v", list)
	}
}

func TestDeleteCopies(t *testing.T) {
	a, dir := copiesFixture(t)
	startLanes(t, a)
	c := newClient(t, a)
	look := func(want float64) {
		t.Helper()
		if v := c.do("POST", "copies/look", nil, "", 200); v["series"] != want {
			t.Errorf("looked at %v series, not %v", v["series"], want)
		}
	}
	look(2)
	jobs, _ := a.jobs(`1`)
	for _, i := range waitJob(t, a, jobs[0].ID) {
		if s := filepath.Base(i.path); (s == "S") != (i.state == "ok" && i.Changed == 5) || (s == "T") != (i.state == "skipped" && i.Note == "nocopies") {
			t.Errorf("%+v", i)
		}
	}
	c.do("POST", "copies/look", nil, "", 400)

	found, _ := a.pageCopies(dir)
	etag := map[string]string{}
	for _, f := range found.Files {
		etag[f.Name] = f.Etag
	}
	ask := func(status int, pages ...string) map[string]any {
		t.Helper()
		in := map[string]any{"path": dir}
		var files []map[string]string
		for i := 0; i < len(pages); i += 2 {
			files = append(files, map[string]string{"path": filepath.Join(dir, pages[i]), "pages": pages[i+1], "etag": etag[pages[i]]})
		}
		in["files"] = files
		js, _ := json.Marshal(in)
		return c.do("POST", "copies", nil, string(js), status)
	}
	ask(400)
	ask(400, "S - 0001.cbz", "x")
	ask(400, "S - 0001.cbz", "1", "S - 0001.cbz", "2")
	etag["../T/T - 0001.cbz"] = "x"
	ask(400, "../T/T - 0001.cbz", "1")

	// Another program changes the second one before the job gets there.
	second := filepath.Join(dir, "S - 0002.cbz")
	writeCBZ(t, second, map[string]string{"1.gif": gifPage + "new", "2.gif": gifPage + "b"})
	id := int64(ask(200, "S - 0001.cbz", "3", "S - 0002.cbz", "1, 3, 4", "S - 0003_0001.cbz", "1, 2")["id"].(float64))
	got := ""
	for _, i := range waitJob(t, a, id) {
		got += fmt.Sprintf(" %s %d %s,", i.state, i.Changed, i.Note)
	}
	if got != " ok 1 , error 0 changed, ok 2 wholefile," {
		t.Error(got)
	}
	if _, err := os.Stat(filepath.Join(dir, "S - 0003_0001.cbz")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the second chapter 3: %v", err)
	}
	for name, want := range map[string]int{"S - 0001.cbz": 2, "S - 0002.cbz": 2, "S - 0003.cbz": 2} {
		s, err := openSource(filepath.Join(dir, name))
		if err != nil || len(s.pages()) != want {
			t.Fatalf("%s: %v", name, err)
		}
		s.Close()
	}
	// The number follows by itself, and everything can come back.
	var pages int
	if a.db.QueryRow(`SELECT pages FROM copies WHERE series = ?`, dir).Scan(&pages); pages != 0 {
		t.Errorf("%d copies left", pages)
	}
	if n, err := a.restore(`batch = ?`, id); n != 2 || err != nil {
		t.Errorf("restored %d %v", n, err)
	}
	look(1)
}

func TestCopiesFollowTheFolder(t *testing.T) {
	a, dir := copiesFixture(t)
	a.pageCopies(dir)
	to, err := a.renameFolder(dir, "Z")
	var pages int
	if e := a.db.QueryRow(`SELECT pages FROM copies WHERE series = ?`, to).Scan(&pages); err != nil || e != nil || pages != 5 {
		t.Errorf("%v %v %d", err, e, pages)
	}
}
