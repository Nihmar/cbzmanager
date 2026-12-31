package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func versusFixture(t *testing.T) (a *App, first, second string) {
	root, other := t.TempDir(), t.TempDir()
	first, second = filepath.Join(root, "Some Series"), filepath.Join(other, "some_series [group]")
	page := func(w int) string { return string(pngPage(t, w, w*3/2, color.White)) }
	put := func(dir, name string, pages, width int) {
		all := map[string]string{}
		for i := range pages {
			all[fmt.Sprint(i, ".png")] = page(width)
		}
		writeCBZ(t, filepath.Join(dir, name), all)
	}
	put(first, "Some Series - 0001.cbz", 3, 100)
	put(first, "Some Series - 0002.cbz", 2, 100)
	put(first, "Some Series - 0004.cbz", 2, 100)
	put(first, "notes.cbz", 1, 100)
	put(second, "Other - Chapter 1.cbz", 3, 200)
	put(second, "Other - 2.cbz", 3, 100)
	put(second, "Other - 3.cbz", 2, 100)
	put(second, "Other Vol. 1.cbz", 2, 100)
	os.WriteFile(filepath.Join(second, "Other - 4.cbr"), []byte("x"), 0o644)
	a = testApp(t, root)
	a.allow = append(a.allow, other)
	startLanes(t, a)
	mustScan(t, a)
	return a, first, second
}

func TestVersus(t *testing.T) {
	a, first, second := versusFixture(t)
	v, err := a.versus(first, second)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, p := range v.Pairs {
		text += p.Key
		for _, x := range []*Version{p.A, p.B} {
			if x == nil {
				text += " -"
			} else {
				text += fmt.Sprintf(" %dx%d", x.Pages, x.Width)
			}
		}
		text += "; "
	}
	if text != "0001 3x100 3x200; 0002 2x100 3x100; 0003 - 2x100; 0004 2x100 -; V001 - 2x100; " {
		t.Error(text)
	}
	if len(v.Apart) != 2 {
		t.Errorf("%v", v.Apart)
	}
	if again, _ := a.versus(first, second); again.Pairs[0].B.Width != 200 {
		t.Error("the width is not kept")
	}
	if _, err := a.versus(first, first); err == nil {
		t.Error("a folder with itself")
	}
}

func TestPickVersions(t *testing.T) {
	a, first, second := versusFixture(t)
	c := newClient(t, a)
	query := with("path", first, "with", second)
	var v Versus
	json.Unmarshal(c.request("GET", "versus", query, "").Body.Bytes(), &v)
	pick := func(keys ...string) map[string]Pick {
		out := map[string]Pick{}
		for _, p := range v.Pairs {
			for _, k := range keys {
				if p.Key == k {
					out[k] = Pick{Etag: p.B.Etag}
					if p.A != nil {
						out[k] = Pick{Etag: p.B.Etag, Old: p.A.Etag}
					}
				}
			}
		}
		return out
	}
	send := func(picks map[string]Pick, status int) map[string]any {
		t.Helper()
		js, _ := json.Marshal(map[string]any{"picks": picks, "trash": true})
		return c.do("POST", "versus", query, string(js), status)
	}
	send(nil, 400)
	send(map[string]Pick{"0009": {Etag: "x"}}, 400)
	send(map[string]Pick{"0001": {Etag: "x"}}, 400) // it does not know that there is one already

	want := map[string]string{}
	for key, name := range map[string]string{"0001": "Other - Chapter 1.cbz", "0003": "Other - 3.cbz", "V001": "Other Vol. 1.cbz"} {
		want[key] = read(t, filepath.Join(second, name))
	}
	old := read(t, filepath.Join(first, "Some Series - 0001.cbz"))
	id := int64(send(pick("0001", "0003", "V001"), 200)["id"].(float64))
	waitJob(t, a, id)
	for key, name := range map[string]string{"0001": "Some Series - 0001.cbz", "0003": "Some Series - 0003.cbz", "V001": "Some Series V001.cbz"} {
		if read(t, filepath.Join(first, name)) != want[key] {
			t.Errorf("%s is not the one chosen", name)
		}
	}
	for name, there := range map[string]bool{"Other - Chapter 1.cbz": false, "Other - 3.cbz": false, "Other - 2.cbz": true} {
		if _, err := os.Stat(filepath.Join(second, name)); (err == nil) != there {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := a.restore(`batch = ?`, id); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(first, "Some Series - 0001.cbz")) != old || read(t, filepath.Join(second, "Other - Chapter 1.cbz")) != want["0001"] {
		t.Error("the trash did not give both back")
	}
}

func TestPickChangedMeanwhile(t *testing.T) {
	a, first, second := versusFixture(t)
	target, from := filepath.Join(first, "Some Series - 0003.cbz"), filepath.Join(second, "Other - 3.cbz")
	st, _ := os.Stat(from)
	run := func(p Pick) item {
		t.Helper()
		id, err := a.enqueue("pick", "user", "x", []string{target}, Params{Picks: map[string]Pick{target: p}})
		if err != nil {
			t.Fatal(err)
		}
		return waitJob(t, a, id)[0]
	}
	if r := run(Pick{From: from, Etag: "old"}); r.Note != "changed" {
		t.Errorf("%+v", r)
	}
	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Error("written all the same")
	}
	good := Pick{From: from, Etag: etagOf(st)}
	if r := run(good); r.state != "ok" {
		t.Errorf("%+v", r)
	}
	if r := run(good); r.state != "ok" { // as after a crash: it is there already
		t.Errorf("%+v", r)
	}
	writeCBZ(t, target, map[string]string{"1.gif": gifPage})
	if r := run(good); r.state != "error" {
		t.Errorf("another file was overwritten: %+v", r)
	}
}

// The files of a folder do not always bear its name.
func TestPickKeepsTheNameOfTheSeries(t *testing.T) {
	a, first, second := versusFixture(t)
	for _, n := range []string{"0001", "0002", "0004"} {
		if err := os.Rename(filepath.Join(first, "Some Series - "+n+".cbz"), filepath.Join(first, "Some - "+n+".cbz")); err != nil {
			t.Fatal(err)
		}
	}
	picks := map[string]Pick{}
	for key, name := range map[string]string{"0003": "Other - 3.cbz", "V001": "Other Vol. 1.cbz"} {
		st, err := os.Stat(filepath.Join(second, name))
		if err != nil {
			t.Fatal(err)
		}
		picks[key] = Pick{Etag: etagOf(st)}
	}
	id, err := a.queuePicks(first, second, picks, false)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, a, id)
	for _, name := range []string{"Some - 0003.cbz", "Some V001.cbz"} {
		if _, err := os.Stat(filepath.Join(first, name)); err != nil {
			t.Error(err)
		}
	}
}
