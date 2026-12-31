package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// tableFixture has three chapters of three pages: "1a 1b 1c", "2a 2b 2c" and so on.
func tableFixture(t *testing.T) (a *App, dir string, etag func(n int) string) {
	root := t.TempDir()
	dir = filepath.Join(root, "S")
	for i := 1; i <= 3; i++ {
		pages := map[string]string{"notes.txt": "x"}
		for _, c := range "abc" {
			pages[string(c)+".gif"] = fmt.Sprint(gifPage, i, string(c))
		}
		writeCBZ(t, filepath.Join(dir, fmt.Sprintf("S - 000%d.cbz", i)), pages)
	}
	a = testApp(t, root)
	mustScan(t, a)
	return a, dir, func(n int) string {
		st, err := os.Stat(filepath.Join(dir, fmt.Sprintf("S - 000%d.cbz", n)))
		if err != nil {
			t.Fatal(err)
		}
		return etagOf(st)
	}
}

// contents lists the pages of a file in reading order: "1a 1b 1c".
func contents(t *testing.T, p string) string {
	t.Helper()
	var out []string
	for _, e := range pagesOf(t, p) {
		b, err := e.bytes()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.TrimPrefix(string(b), gifPage))
	}
	return strings.Join(out, " ")
}

// tableOf reads "1 = 1a 1b 2c; new = 2a": the files as they should become.
func tableOf(etag func(int) string, text string) (out []TableFile) {
	for _, part := range strings.Split(text, ";") {
		name, pages, _ := strings.Cut(part, "=")
		f := TableFile{Name: "S - 0009.cbz"}
		if name = strings.TrimSpace(name); name != "new" {
			f = TableFile{Name: "S - 000" + name + ".cbz", Etag: etag(int(name[0] - '0'))}
		}
		for _, p := range strings.Fields(pages) {
			f.Pages = append(f.Pages, struct {
				File string
				N    int
			}{"S - 000" + p[:1] + ".cbz", int(p[1] - 'a')})
		}
		out = append(out, f)
	}
	return out
}

func TestSaveTable(t *testing.T) {
	a, dir, etag := tableFixture(t)
	file := func(n int) string { return filepath.Join(dir, fmt.Sprintf("S - 000%d.cbz", n)) }
	a.db.Exec(`INSERT INTO edits VALUES (?, '', '{}', 0)`, dir)

	good := tableOf(etag, "1 = 1a; 2 = 1c 2a 2b; 3 =; new = 3c 2c 3a")
	before := snapshot(t, dir)
	for name, text := range map[string]string{
		"a page twice":            "1 = 1a 1a",
		"a page in two files":     "1 = 1a 1b; 2 = 1a",
		"a page that is not":      "1 = 1a 1d",
		"a file not on the table": "1 = 1a 2a",
		"an empty new file":       "1 = 1a; new =",
		"nothing but a new file":  "new = 1a",
		"the same file twice":     "1 = 1a; 1 = 1b",
	} {
		if err := a.saveTable(dir, tableOf(etag, text)); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	for _, name := range []string{"../x.cbz", "x.txt", ".x.cbz"} {
		bad := slices.Clone(good)
		bad[3].Name = name
		if a.saveTable(dir, bad) == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	old := slices.Clone(good)
	old[0].Etag = "old"
	if err := a.saveTable(dir, old); !errors.Is(err, errChanged) {
		t.Errorf("a file changed meanwhile: %v", err)
	}
	if got := snapshot(t, dir); fmt.Sprint(got) != fmt.Sprint(before) {
		t.Fatal("a refused table changed the files")
	}

	if err := a.saveTable(dir, good); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{file(1): "1a", file(2): "1c 2a 2b", file(9): "3c 2c 3a"} {
		if got := contents(t, p); got != want {
			t.Errorf("%s: %s instead of %s", filepath.Base(p), got, want)
		}
	}
	if got := names(t, file(2)); !slices.Equal(got, []string{"page_0001.gif", "page_0002.gif", "page_0003.gif", "notes.txt"}) {
		t.Errorf("%v", got)
	}
	if got := names(t, file(1)); !slices.Equal(got, []string{"a.gif", "notes.txt"}) { // in order already
		t.Errorf("%v", got)
	}
	if _, err := os.Stat(file(3)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the emptied file is still there: %v", err)
	}
	var drafts int
	if a.db.QueryRow(`SELECT COUNT(*) FROM edits`).Scan(&drafts); drafts != 0 {
		t.Error("the draft is still there")
	}
	groups, _ := a.trashGroups()
	if len(groups) != 1 || groups[0].Files != 3 || groups[0].Reason != "table" {
		t.Fatalf("trash: %+v", groups)
	}
	if _, err := a.restore(`batch = ?`, groups[0].Batch); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if got, want := contents(t, file(i)), fmt.Sprintf("%da %[1]db %[1]dc", i); got != want {
			t.Errorf("restored %d: %s", i, got)
		}
	}
}

// When one file cannot be written, those before it come back.
func TestSaveTableAllOrNothing(t *testing.T) {
	a, dir, etag := tableFixture(t)
	before := snapshot(t, dir)
	good := tableOf(etag, "1 = 1a; 2 = 1b 1c 2a 2b; new = 2c")
	defer func(f func(string, string) error) { osRename = f }(osRename)
	osRename = func(from, to string) error {
		if filepath.Base(from) == "S - 0002.cbz" {
			return fs.ErrPermission
		}
		return os.Rename(from, to)
	}
	if err := a.saveTable(dir, good); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("%v", err)
	}
	got := snapshot(t, dir)
	delete(before, dir) // only the time of the folder may change
	delete(got, dir)
	if fmt.Sprint(got) != fmt.Sprint(before) {
		t.Errorf("before %v, after %v", before, got)
	}
}

func TestTableEndpoint(t *testing.T) {
	a, dir, etag := tableFixture(t)
	c := newClient(t, a)
	body, _ := json.Marshal(tableOf(etag, "1 = 1b 1c; 2 = 1a 2a 2b 2c"))
	c.do("POST", "table", with("path", filepath.Dir(a.dataDir)), string(body), 403)
	c.do("POST", "table", with("path", dir), "x", 400)
	c.do("POST", "table", with("path", dir), string(body), 204)
	if got := contents(t, filepath.Join(dir, "S - 0002.cbz")); got != "1a 2a 2b 2c" {
		t.Error(got)
	}
}
