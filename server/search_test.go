package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The sources that TestSearch does not ask one by one.
func TestOtherSources(t *testing.T) {
	n := &internet{&http.Client{Transport: answers{
		"openverse.org": `{"results":[{"title":"O","url":"u","thumbnail":"t","foreign_landing_url":"p","license":"by"},{"title":"no address"}]}`,
		"anilist.co": `{"data":{"Page":{"media":[{"title":{"english":null,"romaji":"R"},"startDate":{"year":2018},"coverImage":{"extraLarge":"x","large":"l"},"siteUrl":"p"},
			{"title":{"english":"E","romaji":"F"},"synonyms":["other","Q!"],"startDate":{"year":null},"coverImage":{"extraLarge":"y","large":"m"},"siteUrl":"s"}]}}}`,
		"artic.edu": `{"data":[{"id":1,"title":"A","artist_title":"B","date_display":"1890","image_id":"i","is_public_domain":true},
			{"id":2,"image_id":"j"},{"id":3,"title":"no picture"}]}`,
		"clevelandart.org":       `{"data":[{"title":"C","creation_date":"1700","url":"p","share_license_status":"CC0","creators":[{"description":"D"}],"images":{"web":{"url":"w"},"print":{"url":"q"}}},{"title":"E","images":{"web":{"url":"w2"}}}]}`,
		"wellcomecollection.org": `{"results":[{"id":"x1","title":"W","thumbnail":{"url":"https://i/thumbs/b1/full/!200,200/0/default.jpg","license":{"label":"PDM"}}},{"id":"x2","title":"V","thumbnail":{"url":"https://plain"}}]}`,
	}}}
	for name, want := range map[string][]Found{
		"anilist":   {{"anilist", "R (2018)", "x", "l", "p", "publisher"}, {"anilist", "Q!", "y", "m", "s", "publisher"}},
		"openverse": {{"openverse", "O", "u", "t", "p", "by"}},
		"artic": {{"artic", "A (1890) - B", "https://www.artic.edu/iiif/2/i/full/843,/0/default.jpg", "https://www.artic.edu/iiif/2/i/full/200,/0/default.jpg", "https://www.artic.edu/artworks/1", "publicdomain"},
			{"artic", "?", "https://www.artic.edu/iiif/2/j/full/843,/0/default.jpg", "https://www.artic.edu/iiif/2/j/full/200,/0/default.jpg", "https://www.artic.edu/artworks/2", "copyright"}},
		"cleveland": {{"cleveland", "C (1700) - D", "q", "w", "p", "CC0"}, {"cleveland", "E", "w2", "w2", "", ""}},
		"wellcome": {{"wellcome", "W", "https://i/image/b1/full/1200,/0/default.jpg", "https://i/thumbs/b1/full/!200,200/0/default.jpg", "https://wellcomecollection.org/works/x1", "PDM"},
			{"wellcome", "V", "https://plain", "https://plain", "https://wellcomecollection.org/works/x2", ""}},
	} {
		got, err := n.search(t.Context(), name, "q")
		if err != nil || len(got) != len(want) {
			t.Fatalf("%s: %+v %v", name, got, err)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s:\n got %+v\nwant %+v", name, got[i], want[i])
			}
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSearchFailures(t *testing.T) {
	answer := func(status int, body string) *internet {
		return &internet{&http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			w.WriteHeader(status)
			w.WriteString(body)
			return w.Result(), nil
		})}}
	}
	down := &internet{&http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })}}
	for _, c := range []struct {
		n    *internet
		from string
		want string
	}{
		{answer(429, ""), "nasa", "toomany"},
		{answer(500, ""), "nasa", "unreachable"},
		{answer(200, "<html>"), "nasa", "badanswer"},
		{answer(200, `{"error":{"code":"ratelimited"}}`), "wikimedia", "toomany"},
		{down, "met", "unreachable"},
		{down, "all", "unreachable"},
		{down, "bing", "badrequest"},
	} {
		if _, err := c.n.search(t.Context(), c.from, "q"); !errors.Is(err, userError(c.want)) {
			t.Errorf("%s: %v instead of %s", c.from, err, c.want)
		}
	}
	for name := range sources { // nothing found is no failure, and shows as an empty list
		if got, err := answer(200, "{}").search(t.Context(), name, "q"); err != nil || got == nil || len(got) != 0 {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if got, err := down.search(t.Context(), "nasa", ""); err != nil || got == nil {
		t.Errorf("no words, no request: %v", err)
	}
	if _, err := answer(200, "12345").get(t.Context(), "https://x", 4); !errors.Is(err, userError("toolarge")) {
		t.Errorf("%v", err)
	}
}

// Nothing but the words typed may leave the house.
func TestRequestsSayNothingAboutTheUser(t *testing.T) {
	seen := 0
	n := &internet{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		seen++
		words, headers := strings.Contains(r.URL.RawQuery, "two+words"), 1
		if r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			words, headers = strings.Contains(string(body), `"two words"`), 2 // the type of the body
		}
		if len(r.Header) != headers || r.Header.Get("User-Agent") != userAgent || r.URL.Scheme != "https" || !words {
			t.Errorf("%s %v", r.URL, r.Header)
		}
		w := httptest.NewRecorder()
		w.WriteString("{}")
		return w.Result(), nil
	})}}
	for name := range sources {
		n.search(t.Context(), name, "two words")
	}
	if seen != len(sources) {
		t.Errorf("%d requests", seen)
	}
}

func TestPublicAddresses(t *testing.T) {
	for address, public := range map[string]bool{
		"93.184.216.34:443": true, "[2606:4700::1111]:443": true,
		"10.0.0.1:80": false, "172.16.0.1:80": false, "192.168.1.1:80": false, "127.0.0.1:80": false, "0.0.0.0:80": false, "169.254.1.1:80": false,
		"100.64.0.1:80": false, "[::1]:80": false, "[fd00::1]:80": false, "[fe80::1]:80": false, "[::ffff:10.0.0.1]:80": false, "224.0.0.1:80": false, "nonsense": false,
	} {
		if err := publicOnly("tcp", address, nil); (err == nil) != public {
			t.Errorf("%s: %v", address, err)
		}
	}
}

// Every code the server can send needs words in the interface.
func TestEveryErrorHasWords(t *testing.T) {
	js := read(t, "web/src/i18n.svelte.js")
	list, _ := os.ReadDir(".")
	codes := map[string]string{"unsupported": "archive.go", "notfound": "web.go", "exists": "web.go", "permission": "web.go", "forbidden": "web.go", "checksum": "archive.go"}
	for _, f := range list {
		if strings.HasSuffix(f.Name(), ".go") && !strings.HasSuffix(f.Name(), "_test.go") {
			for _, m := range regexp.MustCompile(`(?:userError|errors\.New)\("([a-z]+)"\)`).FindAllStringSubmatch(read(t, f.Name()), -1) {
				codes[m[1]] = f.Name()
			}
		}
	}
	delete(codes, "skipped") // errSkipped and an interrupted command are no messages of the server
	delete(codes, "interrupted")
	if len(codes) < 25 {
		t.Fatalf("only %d codes found", len(codes))
	}
	for code, file := range codes {
		if !strings.Contains(js, " err_"+code+":") {
			t.Errorf("%s sends %q, which has no words", file, code)
		}
	}
}
