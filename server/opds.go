package main

import (
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The catalogue for reading apps: OPDS 1.2, with the page streaming extension
// for the apps that can read without downloading.

const (
	feedPage     = 50
	navigation   = "application/atom+xml;profile=opds-catalog;kind=navigation"
	acquisition  = "application/atom+xml;profile=opds-catalog;kind=acquisition"
	relImage     = "http://opds-spec.org/image"
	relThumbnail = "http://opds-spec.org/image/thumbnail"
	relFile      = "http://opds-spec.org/acquisition"
	relStream    = "http://vaemendis.net/opds-pse/stream"
)

type feedLink struct {
	Rel    string `xml:"rel,attr,omitempty"`
	Href   string `xml:"href,attr"`
	Type   string `xml:"type,attr,omitempty"`
	Length int64  `xml:"length,attr,omitempty"`
	Count  int    `xml:"pse:count,attr,omitempty"`
	Last   int    `xml:"pse:lastRead,attr,omitempty"` // counts from 1
}

type feedText struct {
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

type feedEntry struct {
	Title   string     `xml:"title"`
	ID      string     `xml:"id"`
	Updated string     `xml:"updated"`
	Content feedText   `xml:"content"`
	Links   []feedLink `xml:"link"`
}

type feed struct {
	XMLName xml.Name    `xml:"feed"`
	NS      string      `xml:"xmlns,attr"`
	PSE     string      `xml:"xmlns:pse,attr"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated string      `xml:"updated"`
	Author  string      `xml:"author>name"`
	Links   []feedLink  `xml:"link"`
	Entries []feedEntry `xml:"entry"`
}

func feedID(s string) string { return fmt.Sprintf("urn:cbzmanager:%x", sha256.Sum256([]byte(s)))[:47] }

func feedTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func opdsURL(what string, pairs ...string) string {
	q := url.Values{}
	for i := 0; i < len(pairs); i += 2 {
		q.Set(pairs[i], pairs[i+1])
	}
	return "/opds/" + what + "?" + q.Encode()
}

func mediaType(p string) string {
	if isCBR(p) {
		return "application/vnd.comicbook-rar"
	}
	return "application/vnd.comicbook+zip"
}

// feedWords are the few words the server itself says, by the language of the app.
func feedWords(r *http.Request) (series, latest, reading, pages string) {
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "it") {
		return "Tutte le serie", "Aggiornate di recente", "Continua a leggere", "pagine"
	}
	return "All series", "Recently updated", "Continue reading", "pages"
}

func writeFeed(w http.ResponseWriter, r *http.Request, kind, title string, entries []feedEntry, more bool) {
	f := feed{NS: "http://www.w3.org/2005/Atom", PSE: "http://vaemendis.net/opds-pse/ns", ID: feedID(r.URL.String()), Title: title,
		Updated: feedTime(time.Now()), Author: "cbzmanager", Entries: entries, Links: []feedLink{
			{Rel: "self", Href: r.URL.String(), Type: kind},
			{Rel: "start", Href: "/opds", Type: navigation},
			{Rel: "search", Href: "/opds/search.xml", Type: "application/opensearchdescription+xml"},
			{Rel: "search", Href: "/opds/series?q={searchTerms}", Type: "application/atom+xml"},
		}}
	if more {
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(feedPageOf(r)+1))
		f.Links = append(f.Links, feedLink{Rel: "next", Href: r.URL.Path + "?" + q.Encode(), Type: kind})
	}
	w.Header().Set("Content-Type", kind+";charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(xml.Header))
	xml.NewEncoder(w).Encode(f)
}

func feedPageOf(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	return max(0, n)
}

// cut returns one page of a list and whether more follow.
func cut[T any](list []T, page int) ([]T, bool) {
	list = list[min(len(list), page*feedPage):]
	return list[:min(len(list), feedPage)], len(list) > feedPage
}

func seriesEntry(s Series) feedEntry {
	v := strconv.FormatInt(s.Modified, 10)
	if s.LTR {
		v += "l"
	}
	cover := opdsURL("cover", "path", s.Path, "v", v)
	return feedEntry{s.Name, feedID(s.Path), feedTime(time.Unix(s.Modified, 0)), feedText{"text", strconv.Itoa(s.Volumes + s.Chapters + s.Others)}, []feedLink{
		{Rel: "subsection", Href: opdsURL("folder", "path", s.Path), Type: acquisition},
		{Rel: relImage, Href: cover, Type: "image/jpeg"}, {Rel: relThumbnail, Href: cover, Type: "image/jpeg"}}}
}

func fileEntry(f FileInfo, pages string) feedEntry {
	var mtime int64
	fmt.Sscanf(f.Etag, "%x-", &mtime)
	cover := opdsURL("thumb", "path", f.Path, "n", strconv.Itoa(coverPage), "v", f.Etag)
	e := feedEntry{strings.TrimSuffix(f.Name, filepath.Ext(f.Name)), feedID(f.Path), feedTime(time.Unix(0, mtime)), feedText{Type: "text"}, []feedLink{
		{Rel: relImage, Href: cover, Type: "image/jpeg"}, {Rel: relThumbnail, Href: cover, Type: "image/jpeg"},
		// The name at the end is what some apps save the file as.
		{Rel: relFile, Href: "/opds/download/" + url.PathEscape(f.Name) + "?" + url.Values{"path": {f.Path}}.Encode(), Type: mediaType(f.Name), Length: f.Size}}}
	if f.Info != nil && f.Pages > 0 {
		e.Content.Text = fmt.Sprintf("%d %s", f.Pages, pages)
		l := feedLink{Rel: relStream, Href: opdsURL("page", "path", f.Path, "v", f.Etag) + "&n={pageNumber}", Type: "image/jpeg", Count: f.Pages}
		if f.Reading != nil {
			l.Last = min(f.Reading.Page+1, f.Pages)
		}
		e.Links = append(e.Links, l)
	}
	return e
}

// lookInto counts the pages of the files nobody looked into yet: without the
// number an app cannot read them page by page.
func (a *App) lookInto(files []FileInfo) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 16)
	for i := range files {
		f := &files[i]
		if !f.Pending && f.Info != nil {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if st, err := os.Stat(f.Path); err == nil {
				if info, err := a.info(f.Path, st); err == nil {
					f.Info = info
				}
			}
		})
	}
	wg.Wait()
}

func (a *App) opdsRoot(w http.ResponseWriter, r *http.Request) {
	all, latest, reading, _ := feedWords(r)
	var entries []feedEntry
	for _, l := range [][3]string{{reading, "/opds/reading", acquisition}, {latest, "/opds/series?sort=new", navigation}, {all, "/opds/series", navigation}} {
		entries = append(entries, feedEntry{l[0], feedID(l[1]), feedTime(time.Now()), feedText{Type: "text"}, []feedLink{{Rel: "subsection", Href: l[1], Type: l[2]}}})
	}
	writeFeed(w, r, navigation, "cbzmanager", entries, false)
}

func (a *App) opdsSeries(w http.ResponseWriter, r *http.Request) {
	list, err := a.Series()
	if err != nil {
		fail(w, r, err)
		return
	}
	title, latest, _, _ := feedWords(r)
	if q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q"))); q != "" {
		title = q
		list = slices.DeleteFunc(list, func(s Series) bool { return !strings.Contains(strings.ToLower(s.Name), q) })
	}
	slices.SortStableFunc(list, func(a, b Series) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	if r.URL.Query().Get("sort") == "new" {
		title = latest
		slices.SortStableFunc(list, func(a, b Series) int { return int(b.Modified - a.Modified) })
	}
	list, more := cut(list, feedPageOf(r))
	var entries []feedEntry
	for _, s := range list {
		entries = append(entries, seriesEntry(s))
	}
	writeFeed(w, r, navigation, title, entries, more)
}

func (a *App) opdsFolder(w http.ResponseWriter, r *http.Request) {
	dir, err := a.queryPath(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	files, dirs, err := a.readFolder(dir, true)
	if err != nil {
		fail(w, r, err)
		return
	}
	var entries []feedEntry
	page := feedPageOf(r)
	if page == 0 {
		for _, d := range dirs {
			entries = append(entries, feedEntry{d.Name, feedID(d.Path), feedTime(time.Now()), feedText{Type: "text"},
				[]feedLink{{Rel: "subsection", Href: opdsURL("folder", "path", d.Path), Type: acquisition}}})
		}
	}
	names, byName := []string{}, map[string]FileInfo{}
	for _, f := range files {
		names = append(names, f.Name)
		byName[f.Name] = f
	}
	sortReading(names)
	names, more := cut(names, page)
	shown := []FileInfo{}
	for _, n := range names {
		shown = append(shown, byName[n])
	}
	a.lookInto(shown)
	_, _, _, pages := feedWords(r)
	for _, f := range shown {
		entries = append(entries, fileEntry(f, pages))
	}
	writeFeed(w, r, acquisition, filepath.Base(dir), entries, more)
}

func (a *App) opdsReading(w http.ResponseWriter, r *http.Request) {
	list, err := a.toContinue()
	if err != nil {
		fail(w, r, err)
		return
	}
	files := []FileInfo{}
	for _, c := range list {
		f := FileInfo{Name: c.Name, Path: c.Path, Etag: c.Etag}
		if c.Pages > 0 {
			f.Reading = c.Reading
		}
		files = append(files, f)
	}
	a.lookInto(files)
	_, _, title, pages := feedWords(r)
	var entries []feedEntry
	for _, f := range files {
		entries = append(entries, fileEntry(f, pages))
	}
	writeFeed(w, r, acquisition, title, entries, false)
}

// opds serves the catalogue. Apps cannot fill in the login page, so they send
// the password with every request; the files come from the API's own handlers.
func (a *App) opds(auth *Auth, api http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /opds", a.opdsRoot)
	mux.HandleFunc("GET /opds/{$}", a.opdsRoot)
	mux.HandleFunc("GET /opds/series", a.opdsSeries)
	mux.HandleFunc("GET /opds/folder", a.opdsFolder)
	mux.HandleFunc("GET /opds/reading", a.opdsReading)
	mux.HandleFunc("GET /opds/search.xml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/opensearchdescription+xml")
		fmt.Fprint(w, xml.Header+`<OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/"><ShortName>cbzmanager</ShortName>`+
			`<Description>cbzmanager</Description><Url type="application/atom+xml" template="/opds/series?q={searchTerms}"/></OpenSearchDescription>`)
	})
	for pattern, what := range map[string]string{"cover": "cover", "thumb": "thumb", "page": "page", "download/{name}": "download"} {
		mux.HandleFunc("GET /opds/"+pattern, func(w http.ResponseWriter, r *http.Request) {
			r = r.Clone(r.Context())
			r.URL.Path, r.URL.RawPath = "/api/"+what, ""
			api.ServeHTTP(w, r)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.valid(r) && !auth.basic(r) {
			w.Header().Set("WWW-Authenticate", `Basic realm="cbzmanager", charset="UTF-8"`)
			http.Error(w, "password", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
