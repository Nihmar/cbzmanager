package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBulkMerge(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	c := newClient(t, a)
	chapters := func(s string, from, to int) string {
		for n := from; n <= to; n++ {
			writeCBZ(t, filepath.Join(root, s, fmt.Sprintf("%s - %04d.cbz", filepath.Base(s), n)), map[string]string{"1.gif": gifPage + fmt.Sprint(s, n)})
		}
		return filepath.Join(root, s)
	}
	covered, plain, few, going := chapters("covered", 1, 9), chapters("Plain", 11, 25), chapters("Few", 1, 6), chapters("Going", 9, 16)
	chapters("Plain/Extra", 1, 9) // merged on its own page
	stale := chapters("Stale", 1, 8)
	// Two volumes of four chapters each: the next ones are as long.
	writeCBZ(t, filepath.Join(going, "Going V001.cbz"), map[string]string{"1.gif": gifPage})
	writeCBZ(t, filepath.Join(going, "Going V002.cbz"), map[string]string{"1.gif": gifPage})
	mustScan(t, a)
	for p, js := range map[string][2]any{covered: {9, "[2,3,4]"}, plain: {24, "[]"}, stale: {7, "[3,4]"}} {
		if _, err := a.db.Exec(`INSERT INTO suggestions (series, sizes, chapters) VALUES (?, ?, ?)`, p, js[1], js[0]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.db.Exec(`INSERT INTO info (path, dir, etag, pages, webp, comicinfo, problems) VALUES (?, ?, 'x', 1, 0, 0, '["damaged"]')`,
		filepath.Join(plain, "Plain - 0012.cbz"), plain); err != nil {
		t.Fatal(err)
	}

	rows := func() map[string]BulkRow {
		t.Helper()
		w := c.request("GET", "merge/all", nil, "")
		var list []BulkRow
		if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != 200 {
			t.Fatal(w.Code, err, w.Body)
		}
		out := map[string]BulkRow{}
		if !slices.IsSortedFunc(list, func(a, b BulkRow) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }) {
			t.Error("not in the order of the names")
		}
		for _, r := range list {
			out[r.Name] = r
		}
		return out
	}
	got := rows()
	for name, want := range map[string]string{
		"covered": "covered 9 0 1 [2 3 4] found 0",
		"Plain":   "Plain 15 0 1 [7 7] none 1",
		"Going":   "Going 8 2 3 [4 4] unknown 0",
		"Stale":   "Stale 8 0 1 [7] unknown 0",
	} {
		r := got[name]
		if s := fmt.Sprintf("%s %d %d %d %v %s %d", r.Series, r.Chapters, r.Volumes, r.Next, r.Sizes, r.Covers, r.Damaged); s != want {
			t.Errorf("%s: %s", name, s)
		}
	}
	if len(got) != 4 {
		t.Errorf("%d rows: a short series or a subfolder is among them", len(got))
	}

	// One is fine, one changed meanwhile, one asks for too much, one comes twice.
	os.Remove(filepath.Join(stale, "Stale - 0008.cbz"))
	type row struct {
		Path, Mark string
		Sizes      []int
	}
	send := func(sources string, rows ...row) map[string]any {
		t.Helper()
		js, _ := json.Marshal(map[string]any{"rows": rows, "sources": sources})
		return c.do("POST", "merge/all", nil, string(js), 200)
	}
	v := send("trash", row{covered, got["covered"].Mark, []int{2, 3}}, row{covered, got["covered"].Mark, []int{2, 3}},
		row{stale, got["Stale"].Mark, []int{7}}, row{plain, got["Plain"].Mark, []int{7, 9}}, row{going, got["Going"].Mark, nil})
	if s := fmt.Sprint(v["queued"], v["failed"]); s != "1 [map[error:changed name:covered] map[error:changed name:Stale] map[error:badrequest name:Plain] map[error:fewchapters name:Going]]" {
		t.Error(s)
	}
	if _, there := rows()["covered"]; there {
		t.Error("a series waiting for its merge is proposed again")
	}
	if v := send("keep", row{plain, got["Plain"].Mark, []int{7}}); v["queued"] != 1.0 {
		t.Errorf("%v", v)
	}
	startLanes(t, a, "user")
	jobs, _ := a.jobs(`kind = 'merge'`)
	if len(jobs) != 2 {
		t.Fatalf("%d jobs", len(jobs))
	}
	for _, j := range jobs {
		for _, r := range waitJob(t, a, j.ID) {
			if r.state != "ok" {
				t.Errorf("%+v", r)
			}
		}
	}
	for dir, want := range map[string]int{covered: 4 + 2, plain: 15 + 1, few: 6} {
		if names, _ := archiveNames(dir); len(names) != want {
			t.Errorf("%s: %v", dir, names)
		}
	}
}

func TestLookForCoversNow(t *testing.T) {
	a, _ := coverFixture(t)
	c := newClient(t, a)
	if v := c.do("POST", "merge/look", nil, "", 200); v["series"] != 1.0 {
		t.Errorf("%v", v)
	}
	startLanes(t, a, "user")
	j, _ := a.jobs(`kind = 'covers'`)
	if r := waitJob(t, a, j[0].ID); r[0].state != "ok" {
		t.Errorf("%+v", r)
	}
	rows, err := a.bulkRows()
	if err != nil || len(rows) != 1 || rows[0].Covers != "found" || fmt.Sprint(rows[0].Sizes) != "[3 3 3]" {
		t.Errorf("%+v %v", rows, err)
	}
	c.do("POST", "merge/look", nil, "", 400) // nothing left
}
