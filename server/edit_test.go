package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func pngOf(m image.Image) []byte {
	var b bytes.Buffer
	png.Encode(&b, m)
	return b.Bytes()
}

func TestChange(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for x := range 40 {
		for y := range 30 {
			m.Set(x, y, color.NRGBA{uint8(x * 5), uint8(y * 8), 100, 255})
		}
	}
	src := pngOf(m)
	open := func(b []byte) image.Image {
		m, _, err := decode(b)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	out, err := Change{Vertical: true, Cuts: []float64{0.75, 0.25, 0.25, 0, 1, 7}, RightToLeft: true}.apply(src, 75)
	if err != nil || len(out) != 3 {
		t.Fatalf("%d pieces, %v", len(out), err)
	}
	if b := open(out[0]).Bounds(); b.Dx() != 10 || b.Dy() != 30 {
		t.Errorf("first piece: %v", b)
	}
	if r, _, _, _ := open(out[0]).At(0, 0).RGBA(); r>>8 != 150 { // the right quarter comes first
		t.Errorf("order of the pieces: %d", r>>8)
	}
	out, _ = Change{Percent: 50}.apply(src, 75)
	if b := open(out[0]).Bounds(); b.Dx() != 20 || b.Dy() != 15 {
		t.Errorf("half size: %v", b)
	}
	out, _ = Change{Matrix: []float64{-1, 0, 0, 255, 0, 2, 0, 0, 0, 0, 1, -200}}.apply(src, 75)
	if c := color.NRGBAModel.Convert(open(out[0]).At(10, 20)); c != (color.NRGBA{205, 255, 0, 255}) {
		t.Errorf("colours: %v", c)
	}
	out, _ = Change{Gamma: 2}.apply(src, 75)
	if c := color.NRGBAModel.Convert(open(out[0]).At(10, 0)); c != (color.NRGBA{113, 0, 160, 255}) {
		t.Errorf("gamma: %v", c)
	}
	for _, bad := range []Change{{Width: 60000, Height: 60000}, {Matrix: []float64{1}}, {Percent: 1e9}} {
		if _, err := bad.apply(src, 75); err == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
	for _, format := range []string{"jpeg", "webp", "bmp"} { // the format stays
		var b bytes.Buffer
		if err := encodeAs(&b, format, m, 90); err != nil {
			t.Fatal(err)
		}
		out, err := Change{Percent: 200}.apply(b.Bytes(), 90)
		if err != nil {
			t.Fatal(err)
		}
		if _, got, _ := decode(out[0]); got != format {
			t.Errorf("%s became %s", format, got)
		}
	}
}

func TestSaveEdit(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	one, two, three := photo(1), photo(2), photo(3)
	writeCBZ(t, p, map[string]string{"1.png": one, "2.png": two, "3.png": three, "credits.txt": "x",
		"ComicInfo.xml": "<ComicInfo><PageCount>3</PageCount><Pages><Page Image=\"0\"/></Pages></ComicInfo>"})
	etag := func() string { st, _ := os.Stat(p); return etagOf(st) }
	first := etag()

	pics, err := a.changePage(p, Page{N: 1}, Change{Cuts: []float64{0.5}})
	if err != nil || len(pics) != 2 || pics[0].Height != 45 || pics[0].Ext != ".png" {
		t.Fatalf("%+v %v", pics, err)
	}
	// Third page first, then the two halves of the second; the first is gone.
	list := []Page{{N: 2, Name: "3.png"}, {Picture: pics[0].Picture, Name: "2.png"}, {Picture: pics[1].Picture, Name: "2.png"}}
	if err := a.saveEdit(p, "old", list, false); !errors.Is(err, errChanged) {
		t.Errorf("a file changed meanwhile: %v", err)
	}
	for _, bad := range [][]Page{nil, {{N: 5, Name: "1.png"}}, {{N: 1, Name: "1.png"}, {N: 1, Name: "2.png"}}, {{N: 1, Name: "../x.png"}}, {{Picture: 99, Name: "1.png"}}} {
		if a.saveEdit(p, first, bad, false) == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
	if etag() != first {
		t.Fatal("a refused edit touched the file")
	}
	if err := a.saveEdit(p, first, list, false); err != nil {
		t.Fatal(err)
	}
	got := names(t, p)
	slices.Sort(got)
	if !slices.Equal(got, []string{"ComicInfo.xml", "credits.txt", "page_0001.png", "page_0002.png", "page_0003.png"}) {
		t.Errorf("%v", got)
	}
	if b, _ := a.pageBytes(p, 0); string(b) != three {
		t.Error("the moved page is not first, or was changed")
	}
	ar, _ := openArchive(p)
	defer ar.Close()
	if b, _ := ar.comicInfo().bytes(); !strings.Contains(string(b), "<PageCount>3<") {
		t.Errorf("page count: %s", b)
	}
	var left int
	if a.db.QueryRow(`SELECT COUNT(*) FROM pictures`).Scan(&left); left != 0 {
		t.Errorf("%d pictures left behind", left)
	}
	// Names in the right order are kept.
	if err := a.saveEdit(p, etag(), []Page{{N: 0, Name: "a.png"}, {N: 2, Name: "b.png"}}, false); err != nil {
		t.Fatal(err)
	}
	if got := names(t, p); !slices.Contains(got, "a.png") || !slices.Contains(got, "b.png") {
		t.Errorf("%v", got)
	}
}

func TestWriteInfo(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	dir := filepath.Join(root, "S")
	with, without := filepath.Join(dir, "S - 0001.cbz"), filepath.Join(dir, "S - 0002_5.cbz")
	writeCBZ(t, with, map[string]string{"1.gif": gifPage, "ComicInfo.xml": "<ComicInfo><Number>1</Number><Writer>old</Writer><X>y</X></ComicInfo>"})
	writeCBZ(t, without, map[string]string{"1.gif": gifPage, "2.gif": gifPage})
	startLanes(t, a)
	p := Params{Fields: map[string]string{"Writer": "new", "Genre": ""}}
	runNow(t, a, "metadata", p, with, without)
	info := func(p string) string {
		ar, _ := openArchive(p)
		defer ar.Close()
		b, _ := ar.comicInfo().bytes()
		return string(b)
	}
	for _, s := range []string{"<Number>1<", "<Writer>new<", "<X>y</X>"} {
		if !strings.Contains(info(with), s) {
			t.Errorf("lacks %s: %s", s, info(with))
		}
	}
	for _, s := range []string{"<Series>S<", "<Number>2.5<", "<Writer>new<", "<PageCount>2<"} {
		if !strings.Contains(info(without), s) {
			t.Errorf("lacks %s: %s", s, info(without))
		}
	}
	if r := runNow(t, a, "metadata", p, with, without); r[0].Note != "same" || r[1].Note != "same" {
		t.Errorf("nothing to change: %+v", r)
	}
}

func TestInternetRefusesPrivateAddresses(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("secret")) }))
	defer s.Close()
	n := newInternet()
	for _, u := range []string{s.URL, "http://192.168.1.1/", "http://100.100.100.100/", "http://[::1]/", "http://[::ffff:127.0.0.1]/", "http://169.254.169.254/"} {
		if _, err := n.get(context.Background(), u, 100); !errors.Is(err, userError("privateaddress")) {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, u := range []string{"file:///etc/passwd", "x", "http://"} {
		if _, err := n.get(context.Background(), u, 100); !errors.Is(err, userError("badaddress")) {
			t.Errorf("%s: %v", u, err)
		}
	}
}

// answers replies to every request with a recorded piece of a real answer.
type answers map[string]string

func (a answers) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	for part, body := range a {
		if strings.Contains(r.URL.String(), part) {
			w.WriteString(body)
			return w.Result(), nil
		}
	}
	w.WriteHeader(404)
	return w.Result(), nil
}

func TestSearch(t *testing.T) {
	n := &internet{&http.Client{Transport: answers{
		"api.mangadex.org/manga": `{"data":[{"id":"m1","attributes":{"title":{"ja":"P"}}}]}`,
		"api.mangadex.org/cover": `{"data":[{"attributes":{"fileName":"a.jpg","volume":"1","locale":"ja"},"relationships":[{"id":"m1","type":"manga"}]},{"attributes":{"fileName":"b.jpg","volume":null}}]}`,
		"openlibrary.org":        `{"docs":[{"key":"/works/1","title":"T","author_name":["A","B"],"cover_i":7,"first_publish_year":1999},{"title":"none"}]}`,
		"wikimedia":              `{"query":{"pages":{"1":{"title":"File:b","index":2,"imageinfo":[{"url":"b","mime":"image/png"}]},"2":{"title":"File:a","index":1,"imageinfo":[{"url":"a","thumburl":"ta","mime":"image/jpeg","extmetadata":{"LicenseShortName":{"value":"CC0"}}}]},"3":{"index":3,"imageinfo":[{"url":"c","mime":"application/pdf"}]}}}}`,
		"v1.1/search":            `{"total":1,"objectIDs":[5]}`,
		"objects/5":              `{"title":"M","objectDate":"1900","isPublicDomain":true,"primaryImage":"full","primaryImageSmall":"small","objectURL":"page"}`,
		"nasa.gov":               `{"collection":{"items":[{"links":[{"href":"http://x/1~thumb.jpg"}],"data":[{"title":"N","nasa_id":"1"}]}]}}`,
	}}}
	for name, want := range map[string]Found{
		"mangadex":    {"mangadex", "P Vol. 1 [ja]", "https://uploads.mangadex.org/covers/m1/a.jpg", "https://uploads.mangadex.org/covers/m1/a.jpg.512.jpg", "https://mangadex.org/title/m1", "publisher"},
		"openlibrary": {"openlibrary", "T (1999) - A", "https://covers.openlibrary.org/b/id/7-L.jpg?default=false", "https://covers.openlibrary.org/b/id/7-M.jpg?default=false", "https://openlibrary.org/works/1", "publisher"},
		"wikimedia":   {"wikimedia", "a", "a", "ta", "", "CC0"},
		"met":         {"met", "M (1900)", "full", "small", "page", "publicdomain"},
		"nasa":        {"nasa", "N", "https://x/1~orig.jpg", "https://x/1~thumb.jpg", "https://images.nasa.gov/details/1", "NASA"},
	} {
		got, err := n.search(context.Background(), name, "q")
		if err != nil || len(got) == 0 || got[0] != want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	if got, err := n.search(context.Background(), "all", "q"); err != nil || len(got) != 6 {
		t.Errorf("all: %d %v", len(got), err)
	}
}

// Old programs wrote names that must not be written again.
func TestSaveEditWithOddNames(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	for i, odd := range []string{`Vol1\001.png`, "/001.png", "./001.png", "a//1.png"} {
		p := filepath.Join(root, "S", fmt.Sprintf("S - %04d.cbz", i))
		writeCBZ(t, p, map[string]string{odd: photo(1), "x2.png": photo(2), "x3.png": photo(3)})
		st, _ := os.Stat(p)
		list := []Page{{N: 0, Name: odd}, {N: 2, Name: "x3.png"}}
		if err := a.saveEdit(p, etagOf(st), []Page{{N: 1, Name: odd}}, false); err == nil {
			t.Errorf("%s: such a name must not be given to another page", odd)
		}
		if err := a.saveEdit(p, etagOf(st), list, false); err != nil {
			t.Errorf("%s: %v", odd, err)
		}
		if got := names(t, p); !slices.Equal(got, []string{"page_0001.png", "page_0002.png"}) {
			t.Errorf("%s: %v", odd, got)
		}
		if b, _ := a.pageBytes(p, 0); string(b) != photo(1) {
			t.Errorf("%s: the pages changed place", odd)
		}
	}
}

func TestRename(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 1.cbz")
	writeCBZ(t, p, map[string]string{"1.png": photo(1), "2.png": photo(2)})
	writeCBZ(t, filepath.Join(root, "S", "taken.cbz"), map[string]string{"1.png": photo(1)})
	if _, err := a.Thumb(p, 0); err != nil {
		t.Fatal(err)
	}
	pics, err := a.changePage(p, Page{N: 0}, Change{Percent: 50})
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	if _, err := a.db.Exec(`INSERT INTO edits VALUES (?, ?, '[]', 1)`, p, etagOf(st)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "x.cbr", "x", "../x.cbz", ".x.cbz", "taken.cbz"} {
		if _, err := a.rename(p, name); err == nil {
			t.Errorf("%q must be refused", name)
		}
	}
	if same, err := a.rename(p, "S - 1.cbz"); same != p || err != nil {
		t.Errorf("the same name: %s %v", same, err)
	}
	to, err := a.rename(p, "S - 0001.cbz")
	if err != nil || to != filepath.Join(root, "S", "S - 0001.cbz") {
		t.Fatal(to, err)
	}
	if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the old name is still there")
	}
	for _, table := range []string{"info", "thumbs", "edits", "pictures"} {
		var n int
		if a.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE path = ?`, to).Scan(&n); n != 1 {
			t.Errorf("%s did not follow: %d rows", table, n)
		}
	}
	if b, err := a.loadPage(to, Page{Picture: pics[0].Picture}); err != nil || len(b) == 0 {
		t.Errorf("the edited page is lost: %v", err)
	}
	if _, err := a.rename(p, "y.cbz"); err == nil {
		t.Error("a file that is not there cannot be renamed")
	}
}
