package main

import (
	"encoding/xml"
	"fmt"
	"image/color"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type readFeed struct {
	Title string `xml:"title"`
	Links []struct {
		Rel  string `xml:"rel,attr"`
		Href string `xml:"href,attr"`
	} `xml:"link"`
	Entries []struct {
		Title   string `xml:"title"`
		ID      string `xml:"id"`
		Updated string `xml:"updated"`
		Content string `xml:"content"`
		Links   []struct {
			Rel    string `xml:"rel,attr"`
			Href   string `xml:"href,attr"`
			Type   string `xml:"type,attr"`
			Length int64  `xml:"length,attr"`
			Count  int    `xml:"http://vaemendis.net/opds-pse/ns count,attr"`
			Last   int    `xml:"http://vaemendis.net/opds-pse/ns lastRead,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

func (f readFeed) titles() (out []string) {
	for _, e := range f.Entries {
		out = append(out, e.Title)
	}
	return out
}

func (f readFeed) next() string {
	for _, l := range f.Links {
		if l.Rel == "next" {
			return l.Href
		}
	}
	return ""
}

func TestCatalogue(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	c := newClient(t, a)
	c.auth.salt = []byte("salt")
	if err := c.auth.set(a.db, "the password"); err != nil {
		t.Fatal(err)
	}
	const odd = "A & <B> #1?"
	for n := 1; n <= 3; n++ {
		writeCBZ(t, filepath.Join(root, odd, fmt.Sprintf("%s - %04d.cbz", odd, n)), map[string]string{"1.gif": gifPage, "2.gif": gifPage + "2"})
	}
	vol := filepath.Join(root, odd, odd+" V001.cbz")
	writeCBZ(t, vol, map[string]string{"1.png": pngPage(t, 60, 90, color.White), "2.gif": gifPage + "2", "3.gif": gifPage})
	writeCBZ(t, filepath.Join(root, odd, "Extra", "x.cbz"), map[string]string{"1.gif": gifPage})
	os.WriteFile(filepath.Join(root, odd, "broken.cbz"), []byte("PK"), 0o644)
	for n := range feedPage + 1 {
		writeCBZ(t, filepath.Join(root, fmt.Sprintf("Series %03d", n), "x.cbz"), map[string]string{"1.gif": gifPage})
	}
	new := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(root, "Series 007", "x.cbz"), new, new)
	mustScan(t, a)

	ask := func(address, password, language string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", address, nil)
		if password != "" {
			r.SetBasicAuth("anybody", password)
		}
		r.Header.Set("Accept-Language", language)
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, r)
		return w
	}
	get := func(address string) (f readFeed) {
		t.Helper()
		w := ask(address, "the password", "")
		if err := xml.Unmarshal(w.Body.Bytes(), &f); w.Code != 200 || err != nil || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/atom+xml") {
			t.Fatal(address, w.Code, err, w.Body)
		}
		for _, e := range f.Entries {
			if _, err := time.Parse(time.RFC3339, e.Updated); err != nil || e.ID == "" || len(e.Links) == 0 {
				t.Errorf("%+v", e)
			}
		}
		return f
	}

	// Nothing without the password.
	for _, p := range []string{"/opds", "/opds/", "/opds/series", "/opds/folder?path=" + root, "/opds/reading", "/opds/search.xml", "/opds/cover", "/opds/thumb", "/opds/page", "/opds/download/x.cbz", "/opds/what"} {
		for _, password := range []string{"", "wrong"} {
			if w := ask(p, password, ""); w.Code != 401 || !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Basic ") {
				t.Errorf("%s with %q: %d", p, password, w.Code)
			}
		}
	}

	home := get("/opds")
	if s := strings.Join(home.titles(), ", "); s != "Continue reading, Recently updated, All series" {
		t.Error(s)
	}
	for _, e := range home.Entries {
		get(e.Links[0].Href)
	}
	if w := ask("/opds/", "the password", "it-IT,it"); !strings.Contains(w.Body.String(), "Tutte le serie") {
		t.Error(w.Body)
	}
	if w := ask("/opds/search.xml", "the password", ""); !strings.Contains(w.Body.String(), `template="/opds/series?q={searchTerms}"`) {
		t.Error(w.Body)
	}

	list := get("/opds/series")
	if len(list.Entries) != feedPage || list.Entries[0].Title != odd {
		t.Errorf("%v", list.titles())
	}
	if rest := get(list.next()); len(rest.Entries) != 2 || rest.next() != "" {
		t.Errorf("%v", rest.titles())
	}
	get("/opds/series?page=99")
	get("/opds/series?page=-3")
	if f := get("/opds/series?sort=new"); f.Entries[0].Title != "Series 007" {
		t.Errorf("%v", f.titles())
	}
	if f := get("/opds/series?q=SERIES+01"); len(f.Entries) != 10 {
		t.Errorf("%v", f.titles())
	}

	// A series: its folders, then its files as they are read.
	if err := a.saveReading(vol, Reading{Page: 1, Pages: 3}); err != nil {
		t.Fatal(err)
	}
	f := get(list.Entries[0].Links[0].Href)
	if s := fmt.Sprintf("%q", f.titles()); s != fmt.Sprintf("%q", []string{"Extra", odd + " V001", odd + " - 0001", odd + " - 0002", odd + " - 0003", "broken"}) {
		t.Error(s)
	}
	if s := get(f.Entries[0].Links[0].Href).titles(); len(s) != 1 {
		t.Errorf("%v", s)
	}
	st, _ := os.Stat(vol)
	want, _ := os.ReadFile(vol)
	links := 0
	for _, l := range f.Entries[1].Links {
		links++
		w := ask(strings.Replace(l.Href, "{pageNumber}", "2", 1), "the password", "")
		switch l.Rel {
		case relFile:
			if w.Body.String() != string(want) || l.Length != st.Size() || w.Header().Get("Content-Type") != l.Type || !strings.Contains(w.Header().Get("Content-Disposition"), "V001.cbz") {
				t.Errorf("%+v %v", l, w.Header())
			}
		case relStream:
			if w.Body.String() != gifPage || l.Count != 3 || l.Last != 2 {
				t.Errorf("%+v %d", l, w.Code)
			}
		default:
			if w.Header().Get("Content-Type") != "image/jpeg" {
				t.Errorf("%+v %d", l, w.Code)
			}
		}
	}
	if links != 4 || f.Entries[1].Content != "3 pages" {
		t.Errorf("%+v", f.Entries[1])
	}
	if broken := f.Entries[5]; len(broken.Links) != 3 { // still to be downloaded, not to be streamed
		t.Errorf("%+v", broken)
	}
	if r := get("/opds/reading"); len(r.Entries) != 1 || r.Entries[0].Title != odd+" V001" || r.Entries[0].Links[3].Last != 2 {
		t.Errorf("%+v", r)
	}

	for p, want := range map[string]int{"/opds/folder?path=/etc": 403, "/opds/download/x?path=/etc/passwd": 403, "/opds/page?n=0&path=/etc": 403,
		"/opds/folder?path=" + root + "/none": 404, "/opds/what": 404} {
		if w := ask(p, "the password", ""); w.Code != want {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	// The password is remembered only as long as it is the right one.
	if err := c.auth.set(a.db, "another one"); err != nil {
		t.Fatal(err)
	}
	if w := ask("/opds", "the password", ""); w.Code != 401 {
		t.Errorf("the old password still works: %d", w.Code)
	}
	if w := ask("/opds", "another one", ""); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
}

func TestMediaType(t *testing.T) {
	if mediaType("a.CBR") != "application/vnd.comicbook-rar" || mediaType("a.cbz") != "application/vnd.comicbook+zip" {
		t.Error("wrong type")
	}
}
