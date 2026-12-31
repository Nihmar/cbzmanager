package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// credits is a page with a few lines on it, moved a little by nudge.
func credits(nudge int) string {
	m := image.NewRGBA(image.Rect(0, 0, 240, 360))
	draw.Draw(m, m.Rect, image.White, image.Point{}, draw.Src)
	for i := range 8 {
		draw.Draw(m, image.Rect(30, 40+i*35+nudge, 200-i*10, 60+i*35+nudge), image.NewUniform(color.Gray{30}), image.Point{}, draw.Src)
	}
	return string(pngOf(m))
}

func TestAlike(t *testing.T) {
	white, black := make([]byte, signSize), make([]byte, signSize)
	for i := range white {
		white[i] = 255
	}
	if alike(white, white) != 100 || alike(white, black) != 0 {
		t.Error(alike(white, white), alike(white, black))
	}
	x, y, other := signOf([]byte(credits(0))), signOf([]byte(credits(3))), signOf([]byte(photo(4)))
	if n := alike(x, y); n < 75 || n == 100 {
		t.Errorf("moved a little: %d", n)
	}
	if n := alike(x, other); n > 60 {
		t.Errorf("another page: %d", n)
	}
	if !isBlank(white) || isBlank(x) || !isBlank(signOf([]byte("broken"))) {
		t.Error("blank pages")
	}
}

func TestFindAlike(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	dir := filepath.Join(root, "S")
	one, two := filepath.Join(dir, "S - 0001.cbz"), filepath.Join(dir, "S - 0002.cbz")
	writeCBZ(t, one, map[string]string{"1.png": photo(1), "2.png": credits(0)})
	writeCBZ(t, two, map[string]string{"1.png": credits(2), "2.png": photo(2), "3.png": "broken"})
	mustScan(t, a)

	c := newClient(t, a)
	look := func() (v Alike) {
		t.Helper()
		js, _ := json.Marshal([]Sample{{one, 1, ""}})
		r := c.request("POST", "alike", with("path", dir), string(js))
		if r.Code != 200 {
			t.Fatal(r.Code, r.Body)
		}
		json.Unmarshal(r.Body.Bytes(), &v)
		return v
	}
	if v := look(); len(v.Unread) != 2 || len(v.Pages) != 0 {
		t.Fatalf("before reading: %+v", v)
	}
	for i, r := range runNow(t, a, "signs", Params{}, one, two) {
		if r.state != "ok" || r.Pages != 2+i {
			t.Errorf("%+v", r)
		}
	}
	v := look()
	if len(v.Unread) != 0 || len(v.Pages) < 2 || v.Pages[0] != (AlikePage{0, 1, 100, false}) || v.Pages[1].File != 1 || v.Pages[1].N != 0 {
		t.Fatalf("%+v", v)
	}
	if v.Files[1].Path != two || v.Files[1].Pages != 3 || v.Files[1].Etag == "" {
		t.Errorf("%+v", v.Files)
	}
	if r := runNow(t, a, "signs", Params{}, one)[0]; r.state != "skipped" {
		t.Errorf("read twice: %+v", r)
	}

	// What is known follows the file, and goes when the file changes or leaves.
	if _, err := a.rename(two, "S - 0003.cbz"); err != nil {
		t.Fatal(err)
	}
	if v = look(); len(v.Unread) != 0 {
		t.Errorf("after renaming: %+v", v.Unread)
	}
	if err := a.discard(newBatch(), "removed", filepath.Join(dir, "S - 0003.cbz"), "", false); err != nil {
		t.Fatal(err)
	}
	var left int
	if a.db.QueryRow(`SELECT COUNT(*) FROM signs`).Scan(&left); left != 1 {
		t.Errorf("%d left", left)
	}
	writeCBZ(t, one, map[string]string{"1.png": photo(1)})
	mustScan(t, a)
	if v = look(); len(v.Unread) != 1 {
		t.Errorf("a file that changed: %+v", v)
	}

	c.do("POST", "alike", with("path", dir), `[]`, 400)
	runNow(t, a, "signs", Params{}, one)
	c.do("POST", "alike", with("path", dir), fmt.Sprintf(`[{"path":%q,"n":7}]`, one), 404)
	// The number of a page of the old file may be any page of the new one.
	st, _ := os.Stat(one)
	old, err := a.findAlike(dir, []Sample{{one, 7, "old"}, {one, 0, etagOf(st)}, {two, 0, "gone"}})
	if err != nil || !slices.Equal(old.Gone, []int{0, 2}) || len(old.Pages) != 1 {
		t.Errorf("%+v %v", old, err)
	}
	c.do("POST", "alike", with("path", "/"), `[]`, 403)
}
