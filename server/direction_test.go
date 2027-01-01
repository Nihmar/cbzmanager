package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"testing"
)

func blank(w, h int) string {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
	return b.String()
}

func TestGuessDirection(t *testing.T) {
	for _, c := range []struct {
		w, h         int
		genre, manga string
		want         string
	}{
		{100, 145, "", "", rightToLeft},
		{100, 145, "Action, Manhwa", "", leftToRight}, // printed
		{100, 145, "Manhwa", "YesAndRightToLeft", rightToLeft},
		{100, 145, "", "No", leftToRight},
		{100, 145, "", "Unknown", rightToLeft},
		{100, 172, "Horror", "", rightToLeft}, // a tall book
		{100, 160, "Drama, Webtoons", "", vertical},
		{100, 160, "Long strip", "", vertical},
		{100, 194, "", "", vertical},
		{100, 1500, "", "YesAndRightToLeft", vertical},
		{0, 0, "Manhwa", "", leftToRight},
	} {
		info := &ComicInfo{Fields: map[string]string{"Genre": c.genre, "Manga": c.manga}}
		// A credits page and an unreadable one say nothing.
		sizes := []pageSize{{c.w, c.h}, {c.w, c.h}, {c.w, c.h}, {150, 100}, {}}
		if got := guessDirection(sizes, info); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	if got := guessDirection(nil, nil); got != rightToLeft {
		t.Error(got)
	}
}

func TestDirectionOfSeries(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	at := func(s, name string) string { return filepath.Join(root, s, name) }
	strip := map[string]string{"1.png": blank(20, 300), "2.png": blank(20, 280), "3.png": blank(20, 30)}
	writeCBZ(t, at("Toon", "Toon - 0001.cbz"), strip)
	writeCBZ(t, at("Toon", "Extra/Toon - SP01.cbz"), strip)

	// A flat jacket: back, spine, front in a western book. The left is red.
	m := image.NewRGBA(image.Rect(0, 0, 1450, 1000))
	draw.Draw(m, m.Rect, image.NewUniform(color.RGBA{0, 0, 255, 255}), image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(0, 0, 725, 1000), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	var b bytes.Buffer
	jpeg.Encode(&b, m, nil)
	writeCBZ(t, at("Tex", "Tex V001.cbz"), map[string]string{"1.jpg": b.String(), "2.png": blank(100, 145), "3.png": blank(100, 145)})
	mustScan(t, a)
	c := newClient(t, a)

	direction := func(what, path string) Direction {
		t.Helper()
		js, _ := json.Marshal(c.do("GET", what, with("path", path), "", 200)["direction"])
		var d Direction
		json.Unmarshal(js, &d)
		return d
	}
	if d := direction("folder", at("Toon", "")); d != (Direction{}) {
		t.Errorf("known before anything was opened: %+v", d)
	}
	if d := direction("archive", at("Toon", "Toon - 0001.cbz")); d != (Direction{"", vertical}) {
		t.Errorf("%+v", d)
	}
	for _, p := range []string{at("Toon", ""), at("Toon", "Extra")} {
		if d := direction("folder", p); d.use() != vertical {
			t.Errorf("%s: %+v", p, d)
		}
	}

	red := func() bool {
		t.Helper()
		data, err := a.Thumb(at("Tex", "Tex V001.cbz"), coverPage)
		if err != nil {
			t.Fatal(err)
		}
		m, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		r, _, b, _ := m.At(m.Bounds().Dx()/2, 50).RGBA()
		return r > b
	}
	if d := direction("archive", at("Tex", "Tex V001.cbz")); d.use() != rightToLeft || !red() {
		t.Errorf("%+v", d)
	}
	set := func(path, d string, want int) {
		t.Helper()
		c.do("PUT", "direction", with("path", path), `{"direction":"`+d+`"}`, want)
	}
	ltr := func() bool {
		s, err := a.Series()
		if err != nil {
			t.Fatal(err)
		}
		return s[0].Name == "Tex" && s[0].LTR
	}
	set(at("Tex", ""), leftToRight, 200)
	if red() || !ltr() {
		t.Error("the front of a western jacket is on the right")
	}
	if d := direction("archive", at("Tex", "Tex V001.cbz")); d != (Direction{leftToRight, rightToLeft}) {
		t.Errorf("%+v", d)
	}
	set(at("Tex", "Tex V001.cbz"), "", 200)
	if !red() || ltr() {
		t.Error("automatic again")
	}
	set(at("Tex", ""), "down", 400)
	c.do("PUT", "direction", with("path", at("Tex", "")), `x`, 400)

	// Outside the libraries every folder is a series of its own.
	if got := a.seriesDir("/elsewhere/X/X - 0001.cbz"); got != filepath.FromSlash("/elsewhere/X") {
		t.Error(got)
	}
}

func TestCoverOfAStrip(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 300, 4400))
	draw.Draw(m, m.Rect, image.White, image.Point{}, draw.Src)
	for y := 2200; y < 2640; y += 20 {
		draw.Draw(m, image.Rect(0, y, 300, y+10), image.Black, image.Point{}, draw.Src)
	}
	got := liveliest(m)
	if got.Rect != image.Rect(0, 0, 300, 440) || got.RGBAAt(0, 5).R != 0 || got.RGBAAt(0, 425).R != 0 {
		t.Errorf("%v", got.Rect)
	}
	// So narrow that a quarter of the height is nothing.
	for w := 1; w < 4; w++ {
		if got := liveliest(image.NewRGBA(image.Rect(0, 0, w, 400))); got.Rect.Dx() != w {
			t.Errorf("%d: %v", w, got.Rect)
		}
	}
}

func TestPageSizes(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.png": blank(30, 40), "2.jpg": string(turned(6)), "3.jpg": "no image", "4.avif": string(avifFile(t, avifDeep))})
	w := newClient(t, a).request("GET", "sizes", with("path", p), "")
	if got := fmt.Sprintln(w.Code, w.Body); got != "200 [[30,40],[16,32],[0,0],[32,16]]\n\n" {
		t.Error(got)
	}
	newClient(t, a).do("GET", "sizes", with("path", filepath.Join(root, "S", "none.cbz")), "", 404)
}
