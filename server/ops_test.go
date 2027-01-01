package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gen2brain/webp"
)

func animation() string {
	frame := func() *image.Paletted {
		return image.NewPaletted(image.Rect(0, 0, 40, 40), color.Palette{color.Black, color.White})
	}
	var b bytes.Buffer
	gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{frame(), frame()}, Delay: []int{1, 1}})
	return b.String()
}

func movingPage(t *testing.T) string {
	t.Helper()
	var frames []image.Image
	for i := range 2 {
		m, _, err := decode([]byte(photo(i)))
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, m)
	}
	var b bytes.Buffer
	if err := webp.EncodeAll(&b, &webp.WEBP{Image: frames, Delay: []int{100, 100}}, webp.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestAnimatedWebPStaysAsItIs(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	moving := movingPage(t)
	wide := string(pngOf(sheet(800, 600, 0, color.White, color.Black)))
	for kind, o := range map[string]Params{"webp": {Reencode: true, Larger: true}, "recipe": {Recipe: &Recipe{Width: 300, Split: true, Black: 100, Yellow: true}}} {
		writeCBZ(t, p, map[string]string{"1.png": wide, "2.webp": moving, "3.png": wide})
		if r := runNow(t, a, kind, o, p)[0]; r.state != "ok" || r.Changed != 2 {
			t.Errorf("%s: %+v", kind, r)
		}
		whole := false
		for _, e := range pagesOf(t, p) {
			b, _ := e.bytes()
			whole = whole || string(b) == moving
		}
		if !whole {
			t.Errorf("%s: the animation is gone", kind)
		}
	}
	if still, err := encodeWebP([]byte(photo(1)), 90); err != nil || movingWebP(still) {
		t.Errorf("a still page: %v", err)
	}
}

func TestWebPOptions(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	run := func(o Params, book map[string]string) ([]string, item) {
		t.Helper()
		writeCBZ(t, p, book)
		r := runNow(t, a, "webp", o, p)[0]
		return names(t, p), r
	}
	two := map[string]string{"1.jpg": photo(1), "1.png": photo(2), "z/2.png": photo(3), "ComicInfo.xml": "<ComicInfo/>"}
	if got, _ := run(Params{KeepNames: true}, two); !slices.Equal(got, []string{"1.webp", "1_2.webp", "z/2.webp"}) {
		t.Errorf("names that clash: %v", got)
	}
	if got, r := run(Params{}, map[string]string{"1.gif": animation(), "2.png": photo(1), "3.jpg": "broken"}); r.Changed != 1 ||
		!slices.Equal(got, []string{"page_0001.gif", "page_0002.webp", "page_0003.jpg"}) {
		t.Errorf("animations and broken pages stay as they are: %v %+v", got, r)
	}
	// The smallest GIF there is grows as WebP.
	var dot bytes.Buffer
	gif.Encode(&dot, image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black, color.White}), nil)
	if _, r := run(Params{}, map[string]string{"1.gif": dot.String()}); r.state != "skipped" || r.Note != "notsmaller" {
		t.Errorf("%+v", r)
	}
	got, r := run(Params{Larger: true}, map[string]string{"1.gif": dot.String()})
	if r.state != "ok" || !slices.Equal(got, []string{"page_0001.webp"}) {
		t.Errorf("larger pages were asked for: %v %+v", got, r)
	}
	good, err := encodeWebP([]byte(photo(1)), 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, r := run(Params{Reencode: true, Quality: 10}, map[string]string{"1.webp": string(good)}); r.Changed != 1 || r.After >= r.Before {
		t.Errorf("again at a lower quality: %+v", r)
	}
	if _, r := run(Params{}, map[string]string{"x.txt": "x"}); r.state == "ok" {
		t.Errorf("no pages: %+v", r)
	}
}

func TestCBROptions(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p, target := filepath.Join(root, "S", "S - 0001.cbr"), filepath.Join(root, "S", "S - 0001.cbz")
	pages := [][2]string{{"1.png", photo(1)}, {"2.png", photo(2)}, {"ComicInfo.xml", "<ComicInfo/>"}}
	for _, solid := range []bool{false, true} {
		writeRARWith(t, p, pages, solid)
		for i := range 2 {
			if b, err := a.pageBytes(p, i); err != nil || string(b) != photo(i+1) {
				t.Errorf("solid %v, page %d: %v", solid, i, err)
			}
		}
		if r := runNow(t, a, "validate", Params{Deep: true, Force: true}, p)[0]; r.state != "ok" || r.Pages != 2 {
			t.Errorf("solid %v: %+v", solid, r)
		}
	}
	writeCBZ(t, target, map[string]string{"old.gif": gifPage})
	r := runNow(t, a, "cbr", Params{Overwrite: true, WebP: true, KeepInfo: true}, p)[0]
	if r.state != "ok" || r.Changed != 2 || r.Output != target || !slices.Equal(names(t, target), []string{"page_001.webp", "page_002.webp", "ComicInfo.xml"}) {
		t.Errorf("%+v %v", r, names(t, target))
	}
	if _, err := os.Stat(p); err != nil {
		t.Error("the CBR was to stay")
	}
	if n, err := a.restore(`1`); n != 1 || err != nil || !slices.Equal(names(t, target), []string{"old.gif"}) {
		t.Errorf("the file replaced must come back: %d %v", n, err)
	}
	os.Remove(target)
	for note, files := range map[string][][2]string{"noimages": {{"x.txt", "x"}}, "truncated": {{"1.png", photo(1)}, {"2.png", ""}}} {
		writeRAR(t, p, files)
		if r := runNow(t, a, "cbr", Params{TrashSource: true}, p)[0]; r.state != "error" || r.Note != note {
			t.Errorf("%s: %+v", note, r)
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: the source is gone", note)
		}
	}
	whole := read(t, p)
	os.WriteFile(p, []byte(whole[:len(whole)/2]), 0o644)
	if r := runNow(t, a, "cbr", Params{TrashSource: true}, p)[0]; r.state != "error" {
		t.Errorf("half a file: %+v", r)
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("a failed conversion left a file")
	}
}

func TestStripInfoAlone(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	for note, book := range map[string]map[string]string{"noimages": {"ComicInfo.xml": "x"}, "noinfo": {"1.gif": gifPage}} {
		writeCBZ(t, p, book)
		if r := runNow(t, a, "comicinfo", Params{}, p)[0]; r.state == "ok" || r.Note != note {
			t.Errorf("%s: %+v", note, r)
		}
	}
}

func TestDeletePagesKeepsMetadataRight(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	book := map[string]string{"ComicInfo.xml": "<ComicInfo><PageCount>12</PageCount></ComicInfo>", "notes.txt": "x"}
	for i := range 12 {
		book[fmt.Sprintf("%02d.gif", i+1)] = gifPage + fmt.Sprint(i+1)
	}
	writeCBZ(t, p, book)
	if r := runNow(t, a, "delete", Params{Pages: "30"}, p)[0]; r.state != "skipped" || r.Note != "nopages" {
		t.Errorf("%+v", r)
	}
	if r := runNow(t, a, "delete", Params{Pages: "1, 10-12"}, p)[0]; r.state != "ok" || r.Changed != 4 {
		t.Errorf("%+v", r)
	}
	ar, _ := openArchive(p)
	defer ar.Close()
	if b, _ := ar.comicInfo().bytes(); !strings.Contains(string(b), "<PageCount>8<") || len(ar.pages()) != 8 {
		t.Errorf("%d pages, %s", len(ar.pages()), b)
	}
	if b, _ := ar.pages()[0].bytes(); string(b) != gifPage+"2" || ar.pages()[0].name != "page_001.gif" {
		t.Errorf("first page: %s", ar.pages()[0].name)
	}
}

// The rest of an archive only has to be readable.
func TestValidateFindsEveryKindOfDamage(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	spoil := func(name string) {
		b := []byte(read(t, p))
		i := bytes.Index(b, []byte(name)) + len(name) + 40
		b[i] ^= 0xff
		os.WriteFile(p, b, 0o644)
	}
	for name, want := range map[string]string{"1.png": "1.png", "notes.txt": "notes.txt"} {
		writeCBZ(t, p, map[string]string{"1.png": photo(1), "2.png": photo(2), "notes.txt": photo(3)})
		spoil(name)
		for _, deep := range []bool{true, false} {
			if r := runNow(t, a, "validate", Params{Deep: deep, Force: true}, p)[0]; r.state != "error" || len(r.Problems) != 1 || r.Problems[0].Name != want {
				t.Errorf("%s, deep %v: %+v", name, deep, r)
			}
		}
	}
	for want, content := range map[string]string{"truncated": "PK\x03\x04", "noimages": ""} {
		if writeCBZ(t, p, nil); content != "" {
			os.WriteFile(p, []byte(content), 0o644)
		}
		if r := runNow(t, a, "validate", Params{}, p)[0]; r.state != "error" || len(r.Problems) != 1 || r.Problems[0].Error != want {
			t.Errorf("%s: %+v", want, r)
		}
	}
}

func TestHugePictureIsRefused(t *testing.T) {
	head := []byte("\x00\x00\x00\x0dIHDR")
	head = binary.BigEndian.AppendUint32(head, 60000)
	head = binary.BigEndian.AppendUint32(head, 60000)
	head = append(head, 8, 2, 0, 0, 0)
	png := append([]byte("\x89PNG\r\n\x1a\n"), head...)
	png = binary.BigEndian.AppendUint32(png, crc32.ChecksumIEEE(head[4:]))
	if _, _, err := decode(png); err == nil || !strings.Contains(err.Error(), "60000x60000") {
		t.Errorf("it would take 10 GB of memory: %v", err)
	}
}

func TestThumbsFollowTheFile(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S V001.cbz")
	writeCBZ(t, p, map[string]string{"1.png": pngPage(t, 880, 600, color.RGBA{200, 30, 30, 255}), "2.png": pngPage(t, 300, 400, color.White)})
	mustScan(t, a)
	size := func(page int) image.Point {
		b, err := a.Thumb(p, page)
		if err != nil {
			t.Fatal(err)
		}
		m, _, _ := image.Decode(bytes.NewReader(b))
		return m.Bounds().Size()
	}
	if s := size(coverPage); s.X >= s.Y {
		t.Errorf("a flat jacket shows its front only: %v", s)
	}
	if s := size(0); s != image.Pt(360, 245) {
		t.Errorf("as a page it is whole: %v", s)
	}
	if s := size(1); s != image.Pt(300, 400) {
		t.Errorf("small pages are not enlarged: %v", s)
	}
	h, _ := a.health()
	if l := h.(map[string]any)["issues"].(map[string]issues)["wide"]; l.Count != 1 {
		t.Errorf("health does not know the jacket: %+v", l)
	}
	writeCBZ(t, p, map[string]string{"1.png": pngPage(t, 500, 700, color.White)})
	if s := size(coverPage); s != image.Pt(360, 504) {
		t.Errorf("the file changed, the picture did not: %v", s)
	}
	if _, err := a.Thumb(p, 1); !errors.Is(err, errNoPage) {
		t.Errorf("%v", err)
	}
	if err := a.pruneThumbs(); err != nil {
		t.Error(err)
	}
}

// The library converts what nobody tried yet, and never the same file twice.
func TestLibraryToWebP(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	var dot bytes.Buffer // grows as WebP
	gif.Encode(&dot, image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black, color.White}), nil)
	at := func(n string) string { return filepath.Join(root, "S", n) }
	writeCBZ(t, at("S - 0001.cbz"), map[string]string{"1.jpg": photo(1), "2.jpg": photo(2), "ComicInfo.xml": "<ComicInfo/>"})
	writeCBZ(t, at("S - 0002.cbz"), map[string]string{"1.gif": dot.String()})
	writeCBZ(t, at("S - 0003.cbz"), map[string]string{"1.webp": "x", "2.webp": "x", "3.jpg": photo(3)})
	writeCBZ(t, at("S - 0004_OLD.cbz"), map[string]string{"1.jpg": photo(4)})
	writeCBZ(t, at("S - 0005.cbr"), map[string]string{"1.jpg": photo(5)})
	mustScan(t, a)
	left := func(want int) {
		t.Helper()
		if s, err := a.Series(); err != nil || len(s) != 1 || s[0].ToWebP != want {
			t.Errorf("%+v %v, want %d", s, err, want)
		}
	}
	left(3) // nobody looked inside
	st, _ := os.Stat(at("S - 0003.cbz"))
	a.info(at("S - 0003.cbz"), st)
	left(2)
	o := Params{KeepInfo: true, KeepNames: true}
	got := map[string]string{}
	for _, i := range runNow(t, a, "webp", o, root) {
		got[filepath.Base(i.path)] = i.state + i.Note
	}
	if !maps.Equal(got, map[string]string{"S - 0001.cbz": "ok", "S - 0002.cbz": "skippednotsmaller"}) {
		t.Errorf("%v", got)
	}
	if n := names(t, at("S - 0001.cbz")); !slices.Equal(n, []string{"1.webp", "2.webp", "ComicInfo.xml"}) {
		t.Errorf("%v", n)
	}
	left(0)
	if _, err := a.addJob("webp", "", []string{root}, o); err == nil {
		t.Error("nothing is left to convert")
	}
	time.Sleep(10 * time.Millisecond)
	writeCBZ(t, at("S - 0002.cbz"), map[string]string{"1.jpg": photo(6), "2.jpg": photo(7)}) // another file
	mustScan(t, a)
	left(1)
}

// What the server writes itself is not to convert, unless its sources were.
func TestWrittenFilesStayConverted(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	left := func(when string, want int) {
		t.Helper()
		n := 0
		s, err := a.Series()
		for _, x := range s {
			n += x.ToWebP
		}
		if err != nil || n != want {
			t.Errorf("%s: %d to convert, want %d (%v)", when, n, want, err)
		}
	}
	merge := func(series string) int64 {
		t.Helper()
		dir := filepath.Join(root, series)
		names, _ := archiveNames(dir)
		plan, err := planMerge(dir, series, names, collectChapters(names, series), []int{2})
		if err != nil {
			t.Fatal(err)
		}
		id, err := enqueueMerge(a, dir, plan, 0)
		if err != nil {
			t.Fatal(err)
		}
		waitJob(t, a, id)
		return id
	}
	// A is converted, B is better left as it is, C is to convert.
	for series, page := range map[string]string{"A": ".webp", "B": ".gif", "C": ".jpg"} {
		for n := 1; n <= 2; n++ {
			writeCBZ(t, filepath.Join(root, series, fmt.Sprintf("%s - %04d.cbz", series, n)),
				map[string]string{"1" + page: gifPage, "2" + page: gifPage + "x", "ComicInfo.xml": "<ComicInfo/>"})
		}
	}
	mustScan(t, a)
	left("nobody looked inside", 6)
	for n := 1; n <= 2; n++ {
		a.setTried(filepath.Join(root, "B", fmt.Sprintf("B - %04d.cbz", n)))
	}
	left("B tried", 4)
	runNow(t, a, "comicinfo", Params{}, filepath.Join(root, "B", "B - 0001.cbz"))
	left("ComicInfo removed", 4)
	merge("A")
	left("WebP chapters merged", 2)
	merge("B")
	left("tried chapters merged", 2)
	id := merge("C")
	left("other chapters merged", 1)
	if _, err := a.undoMerge(fmt.Sprint(id)); err != nil {
		t.Fatal(err)
	}
	left("merge undone", 2)
}

func TestOlderIndexKeepsItsValidations(t *testing.T) {
	a, root := testLibrary(t)
	mustScan(t, a)
	p := filepath.Join(root, "Pluto", "Pluto - 0001.cbz")
	st, _ := os.Stat(p)
	a.info(p, st)
	if _, err := a.db.Exec(`UPDATE info SET depth = 'deep'; ALTER TABLE info DROP COLUMN tried`); err != nil {
		t.Fatal(err)
	}
	if err := a.prepare(nil); err != nil {
		t.Fatal(err)
	}
	if i, err := a.info(p, st); err != nil || i.Depth != "deep" {
		t.Errorf("%+v %v", i, err)
	}
	if _, err := a.Series(); err != nil {
		t.Error(err)
	}
}
