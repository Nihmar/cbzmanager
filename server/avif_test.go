package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"testing"
)

// Both are 32 by 16, the left half red and the right half white. The first asks
// to be turned a quarter to the left, the second has 10 bits a colour.
const (
	avifTurned = "AAAAIGZ0eXBhdmlmAAAAAGF2aWZtaWYxbWlhZk1BMUEAAAD1bWV0YQAAAAAAAAAhaGRscgAAAAAAAAAAcGljdAAAAAAAAAAAAAAAAAAAAAAOcGl0bQAAAAAAAQAAAB5pbG9jAAAAAEQAAAEAAQAAAAEAAAEdAAAAMwAAAChpaW5mAAAAAAABAAAAGmluZmUCAAAAAAEAAGF2MDFDb2xvcgAAAAB0aXBycAAAAFRpcGNvAAAAFGlzcGUAAAAAAAAAIAAAABAAAAAQcGl4aQAAAAADCAgIAAAADGF2MUOBIAAAAAAAE2NvbHJuY2x4AAEAAgAGgAAAAAlpcm90AQAAABhpcG1hAAAAAAAAAAEAAQUBAoMEhQAAADttZGF0EgAKCDgQ/+0gIEDSMiUSAkNKgEEEHyAAANdxJjFILKdyuS4Vz9xvve8SUlDtl4yatZaA"
	avifDeep   = "AAAAIGZ0eXBhdmlmAAAAAGF2aWZtaWYxbWlhZk1BMUEAAADrbWV0YQAAAAAAAAAhaGRscgAAAAAAAAAAcGljdAAAAAAAAAAAAAAAAAAAAAAOcGl0bQAAAAAAAQAAAB5pbG9jAAAAAEQAAAEAAQAAAAEAAAETAAAANAAAAChpaW5mAAAAAAABAAAAGmluZmUCAAAAAAEAAGF2MDFDb2xvcgAAAABqaXBycAAAAEtpcGNvAAAAFGlzcGUAAAAAAAAAIAAAABAAAAAQcGl4aQAAAAADCgoKAAAADGF2MUOBIEAAAAAAE2NvbHJuY2x4AAEAAgAGgAAAABdpcG1hAAAAAAAAAAEAAQQBAoMEAAAAPG1kYXQSAAoIOBD/7WAgQNIyJhICQ0qAgggvIAAA13BMpUgo9H8eTUBJ9sLUavEkHk+7YRbUzH2A"
)

func avifFile(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func near(c color.Color, r, g, b int) bool {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	off := func(x uint8, y int) bool { return max(int(x)-y, y-int(x)) > 8 }
	return !off(n.R, r) && !off(n.G, g) && !off(n.B, b)
}

func TestAddedAVIFBecomesWebP(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	for _, c := range []struct {
		file       string
		w, h       int
		red, white image.Point
	}{
		{avifTurned, 16, 32, image.Pt(8, 26), image.Pt(8, 5)},
		{avifDeep, 32, 16, image.Pt(5, 8), image.Pt(26, 8)},
	} {
		pic, err := a.storePicture(p, avifFile(t, c.file))
		if err != nil {
			t.Fatal(err)
		}
		if pic.Ext != ".webp" || pic.Width != c.w || pic.Height != c.h {
			t.Errorf("%+v", pic)
		}
		data, err := a.loadPage(p, Page{Picture: pic.Picture})
		if err != nil {
			t.Fatal(err)
		}
		m, format, err := decode(data)
		if err != nil || format != "webp" {
			t.Fatal(format, err)
		}
		if !near(m.At(c.red.X, c.red.Y), 200, 30, 60) || !near(m.At(c.white.X, c.white.Y), 255, 255, 255) {
			t.Errorf("wrong colours: %v %v", m.At(c.red.X, c.red.Y), m.At(c.white.X, c.white.Y))
		}
	}
	broken := avifFile(t, avifDeep)
	if _, err := a.storePicture(p, broken[:len(broken)-40]); err == nil {
		t.Error("half a picture must be refused")
	}
	for i := len(broken) - 60; i < len(broken); i++ {
		broken[i] ^= 0x55
	}
	if _, err := a.storePicture(p, broken); err == nil {
		t.Error("a damaged picture must be refused")
	}
	if _, err := a.storePicture(p, []byte("text")); !errors.Is(err, userError("notimage")) {
		t.Error(err)
	}
}

// Pages that are AVIF already count as pages, and can be converted.
func TestAVIFPages(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	defer startLanes(t, a)()
	p := filepath.Join(root, "S", "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.avif": string(avifFile(t, avifDeep)), "2.png": photo(1)})
	if b, err := a.Thumb(p, 0); err != nil || !bytes.HasPrefix(b, []byte("\xff\xd8")) {
		t.Errorf("no thumbnail: %v", err)
	}
	id, err := a.addJob("webp", "", []string{p}, Params{Quality: 75, Larger: true})
	if err != nil {
		t.Fatal(err)
	}
	if l := waitJob(t, a, id); l[0].state != "ok" || l[0].Pages != 2 {
		t.Errorf("%+v", l)
	}
	s, err := openSource(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, e := range s.pages() {
		if ext(e.name) != ".webp" {
			t.Errorf("%s was not converted", e.name)
		}
	}
}
