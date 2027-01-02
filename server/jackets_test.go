package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// comicPage has as many dark panels as said, one under the other.
func comicPage(panels int, tone uint8) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, 300, 450))
	draw.Draw(m, m.Rect, image.White, image.Point{}, draw.Src)
	h := 450 / panels
	for i := range panels {
		r := image.Rect(12, i*h+8, 288, (i+1)*h-8)
		draw.Draw(m, r, image.NewUniform(color.Gray{tone}), image.Point{}, draw.Src)
		draw.Draw(m, r.Inset(r.Dy()/6), image.White, image.Point{}, draw.Src)
	}
	return m
}

func TestPanels(t *testing.T) {
	for n := 1; n <= 5; n++ {
		if g := greyOf(comicPage(n, 40)); g.panels(g.Rect, 3) != n {
			t.Errorf("%d panels, counted %d", n, g.panels(g.Rect, 3))
		}
	}
	two := comicPage(2, 40) // the lower one divided in two
	draw.Draw(two, image.Rect(145, 230, 155, 450), image.White, image.Point{}, draw.Src)
	if g := greyOf(two); g.panels(g.Rect, 3) != 3 {
		t.Errorf("%d instead of 3", g.panels(g.Rect, 3))
	}
	night := comicPage(3, 90) // black between the panels
	for i, v := range night.Pix {
		if i%4 != 3 && v == 255 {
			night.Pix[i] = 0
		}
	}
	if g := greyOf(night); g.panels(g.Rect, 3) != 3 {
		t.Errorf("%d instead of 3 on black", g.panels(g.Rect, 3))
	}
	if g := greyOf(sheet(100, 100, 0, color.White, color.White)); g.ink() != 0 {
		t.Error(g.ink())
	}
}

// Nobody else recovers in its goroutines: the server would stop.
func TestGradeAllSurvivesAPanic(t *testing.T) {
	a := testApp(t, t.TempDir())
	if out := a.gradeAll(2, func(int) (string, int) { panic("a picture nobody expected") }); len(out) != 2 || out[0] != nil {
		t.Errorf("%v", out)
	}
}

func TestJackets(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	dir := filepath.Join(root, "S")
	cover := string(pngPage(t, 300, 450, color.RGBA{220, 40, 30, 255}))
	plain := string(pngOf(comicPage(3, 40)))
	volume := func(n int, first string) string {
		p := filepath.Join(dir, fmt.Sprintf("S V%03d.cbz", n))
		writeCBZ(t, p, map[string]string{"1.png": first, "2.png": plain, "3.png": string(pngOf(comicPage(1, 40))), "4.png": string(pngOf(sheet(300, 450, 0, color.White, color.White))),
			"5.png": string(pngOf(comicPage(2, 40))), "6.png": string(pngOf(sheet(900, 450, 40, color.White, color.Black)))})
		return p
	}
	volume(1, cover)
	volume(2, cover)
	bare := volume(3, plain)
	writeCBZ(t, filepath.Join(dir, "S - 0040.cbz"), map[string]string{"1.png": plain})
	mustScan(t, a)
	c := newClient(t, a)
	var list []Jacket
	json.Unmarshal(c.request("GET", "jackets", with("path", dir), "").Body.Bytes(), &list)
	if len(list) != 3 || list[0].Bare || list[1].Bare || !list[2].Bare || list[2].Path != bare {
		t.Fatalf("%+v", list)
	}
	// The first page, the empty one and the double one are no candidates.
	var pages []int
	json.Unmarshal(c.request("GET", "drawings", with("path", bare), "").Body.Bytes(), &pages)
	if fmt.Sprint(pages) != "[2 4 1]" {
		t.Errorf("%v", pages)
	}
	// Where most have no colour, none is missing.
	volume(1, plain)
	volume(2, plain)
	mustScan(t, a)
	if list, _ = a.jackets(dir); list[2].Bare {
		t.Errorf("%+v", list)
	}
	// Nothing can be added to a CBR.
	os.Rename(bare, strings.TrimSuffix(bare, "z")+"r")
	mustScan(t, a)
	if list, _ = a.jackets(dir); len(list) != 2 {
		t.Errorf("%+v", list)
	}
	if list, err := a.jackets(root); len(list) != 0 || err != nil {
		t.Error(list, err)
	}
	c.do("GET", "jackets", with("path", "/"), "", 403)
	c.do("GET", "drawings", with("path", filepath.Join(dir, "no.cbz")), "", 404)
}

func TestFronts(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	red := color.RGBA{220, 40, 30, 255}
	write := func(name string, first string) {
		writeCBZ(t, filepath.Join(root, name), map[string]string{"1.png": first, "2.png": string(pngOf(comicPage(3, 40)))})
	}
	want := map[string]bool{"Cover": true, "Jacket": true, "Drawn": false, "Strip": false, "Slice": false, "Banner": false}
	write("Cover/Cover V001.cbz", pngPage(t, 300, 450, red))
	write("Cover/Cover V002.cbz", string(pngOf(comicPage(3, 40))))
	write("Cover/Cover - 0001.cbz", string(pngOf(comicPage(3, 40))))
	write("Jacket/Jacket V001.cbz", pngPage(t, 660, 450, red))
	write("Drawn/Drawn - 0001.cbz", string(pngOf(comicPage(3, 40))))
	write("Strip/Strip - 0001.cbz", pngPage(t, 300, 2000, red))
	write("Slice/Slice - 0001.cbz", pngPage(t, 800, 1280, red))
	write("Banner/Banner - 0001.cbz", pngPage(t, 1400, 500, red))
	writeCBZ(t, filepath.Join(root, "Rar", "Rar V001.cbr"), map[string]string{"1.png": "x"})
	mustScan(t, a)
	var list []Front
	json.Unmarshal(newClient(t, a).request("GET", "fronts", nil, "").Body.Bytes(), &list)
	if len(list) != len(want) {
		t.Fatalf("%+v", list)
	}
	for _, f := range list {
		if cover, known := want[f.Name]; !known || f.Cover != cover || f.Etag == "" || filepath.Dir(f.File) != f.Path {
			t.Errorf("%+v", f)
		}
	}
	if list[1].File != filepath.Join(root, "Cover", "Cover V001.cbz") {
		t.Errorf("%+v", list[1])
	}
}
