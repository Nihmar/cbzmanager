package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// issueRows asks for one list of the health page, as the browser gets it.
func issueRows(t *testing.T, c *client, kind string) (l issues) {
	t.Helper()
	js, _ := json.Marshal(c.do("GET", "health", nil, "", 200)["issues"].(map[string]any)[kind])
	if err := json.Unmarshal(js, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestMissingNumbersAndCopies(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	put := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, n := range []string{"A/A - 0002.cbz", "A/A - 0004.cbz", "A/A - 0004_0005.cbz", "A/A - 0009.cbz", "A/A V001.cbz", "A/A V003.cbz",
		"B/B - 0001.cbz", "B/B - 0002.cbz", "B/B - 01.cbr", "B/B - 0001_OLD.cbz", "B/Colour/B Colour - 0001.cbz",
		"C/C - 0007.cbz", "C/C - Extra one.cbz"} {
		put(n, strings.Repeat("x", 10+i))
	}
	put("D/D - 0001.cbz", "same")
	put("D/D - 0003.cbz", "four")
	put("D/D - 0002.cbz", "other")
	if _, err := a.Scan(); err != nil {
		t.Fatal(err)
	}
	c := newClient(t, a)

	l := issueRows(t, c, "gaps")
	if l.Count != 1 || l.Rows[0].Name != "A" || l.Rows[0].Count != 6 {
		t.Fatalf("%+v", l)
	}
	if g := l.Rows[0].Gaps; len(g) != 2 || g[0] != (gap{Chapter, 5, "3, 5-8"}) || g[1] != (gap{Volume, 1, "2"}) {
		t.Errorf("%+v", g)
	}

	copies := issueRows(t, c, "copies")
	if copies.Count != 2 || copies.Rows[0].Name != "B" || copies.Rows[1].Name != "D" {
		t.Fatalf("%+v", copies)
	}
	if f := copies.Rows[0].Files; len(f) != 2 || f[0].Name != "B - 0001.cbz" || f[1].Name != "B - 01.cbr" {
		t.Errorf("another spelling of the same chapter: %+v", f)
	}
	if f := copies.Rows[1].Files; len(f) != 2 || f[0].Name != "D - 0001.cbz" || f[1].Name != "D - 0003.cbz" {
		t.Errorf("the same size: %+v", f)
	}

	set := func(on string) {
		c.do("POST", "health/ignore", nil, `{"issue":"gaps","path":`+strconv.Quote(filepath.Join(root, "A"))+`,"on":`+on+`}`, 204)
	}
	set("true")
	set("true")
	if l := issueRows(t, c, "gaps"); l.Count != 0 || len(l.Ignored) != 1 {
		t.Errorf("not ignored: %+v", l)
	}
	if l := issueRows(t, c, "copies"); l.Count != 2 {
		t.Errorf("the other list changed: %+v", l)
	}
	set("false")
	if l := issueRows(t, c, "gaps"); l.Count != 1 || l.Ignored != nil {
		t.Errorf("still ignored: %+v", l)
	}
	c.do("POST", "health/ignore", nil, `nonsense`, 400)
}

func TestManyGapsAreCutShort(t *testing.T) {
	a := testApp(t, t.TempDir())
	for n := range 40 {
		if _, err := a.db.Exec(`INSERT INTO files VALUES (?, '/r', '/r/S', 'chapter', ?, 1, 1)`, n, n*2+1); err != nil {
			t.Fatal(err)
		}
	}
	l, err := a.findGaps()
	if err != nil || len(l) != 1 || l[0].Count != 39 || !strings.HasSuffix(l[0].Gaps[0].Numbers, "24, …") {
		t.Errorf("%+v %v", l, err)
	}
}
