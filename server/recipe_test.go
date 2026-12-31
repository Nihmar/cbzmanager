package main

import (
	"encoding/base64"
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

// sheet is a page of the given paper with a grey frame of ink on it, and a
// lighter one inside.
func sheet(w, h, margin int, paper, ink color.Color) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Rect, image.NewUniform(paper), image.Point{}, draw.Src)
	r := m.Rect.Inset(margin)
	draw.Draw(m, r, image.NewUniform(ink), image.Point{}, draw.Src)
	draw.Draw(m, r.Inset(4), image.NewUniform(paper), image.Point{}, draw.Src)
	return m
}

func at(m image.Image, x, y int) color.RGBA {
	b := m.Bounds()
	return color.RGBAModel.Convert(m.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
}

func TestCook(t *testing.T) {
	yellowed, faded := color.RGBA{225, 212, 178, 255}, color.RGBA{70, 60, 45, 255}
	page := sheet(400, 600, 40, yellowed, faded)

	c := Recipe{Yellow: true, Black: 100}.cook(page, true)
	if c.Coloured || len(c.Pieces) != 1 {
		t.Fatalf("yellowed paper is no colour: %+v", c)
	}
	if p, i := at(c.Pieces[0], 5, 5), at(c.Pieces[0], 200, 41); min(p.R, p.G, p.B) < 250 || max(i.R, i.G, i.B) > 5 {
		t.Errorf("paper %v, ink %v", p, i)
	}
	if got := at(page, 5, 5); got != yellowed {
		t.Errorf("the source was changed: %v", got)
	}
	c = Recipe{Black: 50}.cook(page, true)
	if p, i := at(c.Pieces[0], 5, 5), at(c.Pieces[0], 200, 41); p.B > 190 || i.B > 35 || i.R < 45 {
		t.Errorf("half black: paper %v, ink %v", p, i)
	}
	// A page with nothing but a few words still loses its yellow.
	bare := sheet(400, 600, 40, yellowed, yellowed)
	bare.Set(200, 300, faded)
	if c = (Recipe{Yellow: true}).cook(bare, true); c.Pieces == nil || at(c.Pieces[0], 5, 5).B < 250 {
		t.Errorf("almost empty page: %+v", c)
	}
	// Colours, dark pages and white ones stay.
	colours := sheet(400, 600, 40, color.White, color.Black)
	draw.Draw(colours, image.Rect(60, 60, 300, 300), image.NewUniform(color.RGBA{200, 30, 30, 255}), image.Point{}, draw.Src)
	for name, m := range map[string]*image.RGBA{
		"colours": colours, "blue": sheet(400, 600, 40, color.RGBA{40, 90, 220, 255}, color.Black), "dark": sheet(400, 600, 40, color.Gray{60}, color.Black),
		"clean": sheet(400, 600, 40, color.White, color.Black),
	} {
		if c := (Recipe{Yellow: true, Black: 100}).cook(m, true); c.Pieces != nil || c.Coloured != (name != "clean") {
			t.Errorf("%s: %+v", name, c)
		}
	}

	c = Recipe{Crop: 14}.cook(page, true)
	if !c.Cropped || c.Pieces[0].Bounds() != image.Rect(38, 37, 362, 563) {
		t.Errorf("borders: %v", c.Pieces[0].Bounds())
	}
	c = Recipe{Crop: 5}.cook(page, true) // never more than asked
	if c.Pieces[0].Bounds() != image.Rect(18, 27, 382, 573) {
		t.Errorf("borders, 5%%: %v", c.Pieces[0].Bounds())
	}
	draw.Draw(page, image.Rect(190, 10, 210, 20), image.NewUniform(faded), image.Point{}, draw.Src) // a page number
	c = Recipe{Crop: 14}.cook(page, true)
	if got := c.Pieces[0].Bounds(); got.Min.Y > 10 || got.Max.Y != 563 {
		t.Errorf("the page number was cut: %v", got)
	}
	full := image.NewRGBA(image.Rect(0, 0, 400, 600)) // drawn up to its edges
	for y := range 600 {
		for x := range 400 {
			full.Set(x, y, color.Gray{uint8((x*7 + y*13) % 256)})
		}
	}
	if c = (Recipe{Crop: 14}).cook(full, true); c.Pieces != nil {
		t.Error("nothing to cut there")
	}

	double := sheet(800, 600, 0, color.White, color.Black)
	draw.Draw(double, image.Rect(0, 0, 400, 600), image.NewUniform(color.Gray{128}), image.Point{}, draw.Src)
	for _, rtl := range []bool{true, false} {
		c = Recipe{Split: true, Width: 300}.cook(double, rtl)
		if len(c.Pieces) != 2 || c.Pieces[0].Bounds().Dx() != 300 || c.Pieces[0].Bounds().Dy() != 450 || (at(c.Pieces[0], 150, 200).R == 128) == rtl {
			t.Errorf("rtl %v: %d pieces", rtl, len(c.Pieces))
		}
	}
	if c = (Recipe{Split: true, Width: 400}).cook(sheet(400, 600, 0, color.White, color.Black), true); c.Pieces != nil {
		t.Error("neither double nor wide")
	}
	if (Recipe{Split: true}).at(0).Split || !(Recipe{Split: true}).at(1).Split {
		t.Error("the first page is a jacket")
	}
}

func TestRecipeCheck(t *testing.T) {
	for _, bad := range []Recipe{{}, {Name: "x"}, {First: -1}, {Crop: 31}, {Black: 101}, {Width: 10}} {
		if bad.check() == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
	for _, c := range [][5]int{{10, 1, 2, 1, 8}, {3, 5, 0, 3, 3}, {3, 1, 2, 1, 1}, {3, 0, 9, 0, 0}} {
		if from, to := (Recipe{First: c[1], Last: c[2]}).left(c[0]); from != c[3] || to != c[4] {
			t.Errorf("%v: %d %d", c, from, to)
		}
	}
}

func TestRecipeJob(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	wide := string(pngOf(sheet(800, 600, 0, color.White, color.Black)))
	small := string(pngOf(sheet(200, 300, 0, color.White, color.Black)))
	writeCBZ(t, p, map[string]string{"1.png": small, "2.png": wide, "3.png": small, "4.png": "broken", "5.gif": gifPage, "notes.txt": "x",
		"ComicInfo.xml": "<ComicInfo><PageCount>5</PageCount></ComicInfo>"})
	r := &Recipe{First: 1, Split: true, Width: 300}
	res := runNow(t, a, "recipe", Params{Recipe: r}, p)[0]
	if res.state != "ok" || res.Changed != 2 {
		t.Fatalf("%+v", res)
	}
	got := names(t, p)
	if !slices.Contains(got, "page_0005.gif") || !slices.Contains(got, "notes.txt") || len(got) != 7 {
		t.Errorf("%v", got)
	}
	if b, _ := a.pageBytes(p, 2); string(b) != small {
		t.Error("a page the recipe does not touch must stay as it is")
	}
	if b, _ := a.pageBytes(p, 3); string(b) != "broken" {
		t.Error("a damaged page must stay as it is")
	}
	if res = runNow(t, a, "recipe", Params{Recipe: &Recipe{Width: 300}}, p)[0]; res.state != "skipped" || res.Note != "norecipe" {
		t.Errorf("%+v", res)
	}
	if res = runNow(t, a, "recipe", Params{Recipe: &Recipe{First: 9}}, p)[0]; res.Note != "allpages" {
		t.Errorf("%+v", res)
	}
	for _, bad := range []*Recipe{nil, {}} {
		if _, err := a.addJob("recipe", "", []string{p}, Params{Recipe: bad}); err == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
}

func TestRecipeEndpoints(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	c := newClient(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.png": photo(1), "2.png": string(pngOf(sheet(800, 600, 0, color.White, color.Black)))})
	before := read(t, p)
	v := c.do("POST", "recipe", with("path", p), `{"n":1,"small":true,"recipe":{"first":1,"split":true}}`, 200)
	pictures := v["pictures"].([]any)
	if len(pictures) != 2 || v["gone"] != false || v["changed"] != true || v["width"] != 400.0 {
		t.Errorf("%v", v)
	}
	jpg, err := base64.StdEncoding.DecodeString(pictures[0].(string))
	if m, format, e := decode(jpg); err != nil || e != nil || format != "jpeg" || m.Bounds().Dx() != 300 {
		t.Error("not a small picture", err, e)
	}
	if v = c.do("POST", "recipe", with("path", p), `{"n":0,"recipe":{"first":1}}`, 200); v["gone"] != true || v["changed"] != false {
		t.Errorf("%v", v)
	}
	c.do("POST", "recipe", with("path", p), `{"n":7,"recipe":{}}`, 404)
	if read(t, p) != before {
		t.Error("trying changed the file")
	}
	if st, _ := os.Stat(p); st == nil {
		t.Fatal()
	}
	c.do("PUT", "recipes", nil, `[{"name":"Old scans","yellow":true,"black":60}]`, 204)
	for _, bad := range []string{`[{"yellow":true}]`, `[{"name":"x"}]`, `{}`} {
		c.do("PUT", "recipes", nil, bad, 400)
	}
	var list []Recipe
	json.Unmarshal(c.request("GET", "recipes", nil, "").Body.Bytes(), &list)
	if fmt.Sprint(list) != fmt.Sprint([]Recipe{{Name: "Old scans", Yellow: true, Black: 60}}) {
		t.Errorf("%+v", list)
	}
}
