package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestReadingOrder(t *testing.T) {
	names := []string{"T - 0010.cbz", "T - 0010_0005.cbz", "T - 0009_OLD.cbz", "T - SP01.cbz", "T V002.cbz", "T - 0100.cbz", "T - 0011.cbz", "T V001.cbz", "T V010.cbz"}
	want := []string{"T V001.cbz", "T V002.cbz", "T V010.cbz", "T - 0010.cbz", "T - 0010_0005.cbz", "T - 0011.cbz", "T - 0100.cbz", "T - SP01.cbz", "T - 0009_OLD.cbz"}
	if sortReading(names); !slices.Equal(names, want) {
		t.Errorf("%v", names)
	}
	names = []string{"Tex 110 - 1880.cbz", "Tex 16 - Il fuoco!.cbz", "Tex 9 - Fuorilegge.cbz"}
	if sortReading(names); names[0] != "Tex 9 - Fuorilegge.cbz" || names[2] != "Tex 110 - 1880.cbz" {
		t.Errorf("%v", names)
	}
}

func TestGoingOnReading(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	three := map[string]string{"1.gif": gifPage, "2.gif": gifPage, "3.gif": gifPage}
	at := func(name string) string { s, _, _ := strings.Cut(name, " "); return filepath.Join(root, s, name) }
	for _, n := range []string{"A V001.cbz", "A - 0008.cbz", "A - 0009.cbz", "A - 0010.cbz", "A - 0010_OLD.cbz", "B - 0001.cbz", "B - 0002.cbz"} {
		writeCBZ(t, at(n), three)
	}
	mustScan(t, a)
	c := newClient(t, a)
	turn := func(name string, page int) {
		t.Helper()
		c.do("PUT", "reading", with("path", at(name)), fmt.Sprintf(`{"page":%d,"pages":3}`, page), 204)
		a.db.Exec(`UPDATE reading SET time = (SELECT MAX(time) + 1 FROM reading) WHERE path = ?`, at(name)) // the clock is too coarse
	}
	mark := func(state string, names ...string) {
		t.Helper()
		for i, n := range names {
			names[i] = strconv.Quote(at(n))
		}
		time.Sleep(3 * time.Millisecond) // later than the last page turned
		c.do("POST", "reading", nil, `{"state":"`+state+`","paths":[`+strings.Join(names, ",")+`]}`, 204)
	}
	see := func(want ...string) {
		t.Helper()
		list, err := a.toContinue()
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, c := range list {
			got = append(got, fmt.Sprint(c.Name, " ", c.Page))
		}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	see()
	turn("A V001.cbz", 1)
	see("A V001.cbz 1")
	turn("A V001.cbz", 2)
	see("A - 0008.cbz 0") // the volume holds what comes before the loose chapters
	turn("B - 0001.cbz", 0)
	see("B - 0001.cbz 0", "A - 0008.cbz 0")
	mark("read", "A - 0008.cbz", "A - 0009.cbz")
	see("A - 0010.cbz 0", "B - 0001.cbz 0")
	turn("A - 0010.cbz", 2)
	see("B - 0001.cbz 0") // nothing left in A: a backup is not the next chapter
	mark("unread", "A - 0010.cbz")
	see("A - 0010.cbz 0", "B - 0001.cbz 0")

	// Reading again what was read before.
	turn("A - 0008.cbz", 1)
	see("A - 0008.cbz 1", "B - 0001.cbz 0")
	turn("A - 0008.cbz", 2)
	see("A - 0010.cbz 0", "B - 0001.cbz 0")

	mark("hidden", "A - 0010.cbz")
	see("B - 0001.cbz 0")

	files := c.do("GET", "folder", with("path", filepath.Join(root, "A")), "", 200)["files"].([]any)
	read := []string{}
	for _, f := range files {
		if r, _ := f.(map[string]any)["reading"].(map[string]any); r["done"] == true {
			read = append(read, f.(map[string]any)["name"].(string))
		}
	}
	if !slices.Equal(read, []string{"A - 0008.cbz", "A - 0009.cbz", "A V001.cbz"}) {
		t.Errorf("marked as read: %v", read)
	}

	// The place follows the file.
	turn("B - 0002.cbz", 1)
	c.do("POST", "rename", nil, `{"path":`+strconv.Quote(at("B - 0002.cbz"))+`,"name":"B - 0003.cbz"}`, 200)
	r := c.do("GET", "archive", with("path", at("B - 0003.cbz")), "", 200)
	if v, _ := r["file"].(map[string]any)["reading"].(map[string]any); v["page"] != 1.0 || r["prev"] != at("B - 0001.cbz") {
		t.Errorf("%v", r)
	}
	see("B - 0003.cbz 1")
	os.Remove(at("B - 0003.cbz"))
	mustScan(t, a)
	see("B - 0001.cbz 0")

	for _, body := range []string{`{"page":3,"pages":3}`, `{"page":-1,"pages":3}`, `{}`, `x`} {
		c.do("PUT", "reading", with("path", at("B - 0001.cbz")), body, 400)
	}
	c.do("POST", "reading", nil, `{"state":"eaten","paths":[]}`, 400)
}
