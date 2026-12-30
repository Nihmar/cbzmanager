package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func pngPage(t *testing.T, w, h int, c color.Color) string {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		m.Set(i%w, i/w, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestServer(t *testing.T) {
	l, root := testLibrary(t)
	writeCBZ(t, filepath.Join(root, "Akira", "Akira V001.cbz"), map[string]string{
		"p2.png": pngPage(t, 800, 1200, color.Black),
		"p1.png": pngPage(t, 800, 1200, color.RGBA{255, 0, 0, 255}),
	})
	mustScan(t, l)
	a, password, err := newAuth(l.db, "")
	if err != nil || password == "" {
		t.Fatalf("no password generated: %v", err)
	}
	a.failDelay = 0
	h := newHandler(l, a)
	do := func(method, url, body, cookie string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	for _, u := range []string{"/api/library", "/api/cover?series=Akira", "/api/nothing"} {
		if w := do("GET", u, "", ""); w.Code != http.StatusUnauthorized {
			t.Errorf("%s without a session: %d", u, w.Code)
		}
	}
	if w := do("POST", "/api/login", `{"password":"wrong"}`, ""); w.Code != http.StatusUnauthorized || w.Header().Get("Set-Cookie") != "" {
		t.Errorf("wrong password: %d", w.Code)
	}
	login := do("POST", "/api/login", `{"password":"`+password+`"}`, "")
	if login.Code != http.StatusNoContent {
		t.Fatalf("login: %d", login.Code)
	}
	cookie, _, _ := strings.Cut(login.Header().Get("Set-Cookie"), ";")
	if w := do("GET", "/api/library", "", cookie); w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"Akira"`) {
		t.Errorf("library: %d %s", w.Code, w.Body)
	}
	forged := strings.Replace(cookie, "=1", "=9", 1) // a later expiry, same signature
	if w := do("GET", "/api/library", "", forged); w.Code != http.StatusUnauthorized {
		t.Errorf("forged session: %d", w.Code)
	}
	if w := do("POST", "/api/scan", "", cookie, "Sec-Fetch-Site", "cross-site"); w.Code != http.StatusForbidden {
		t.Errorf("cross-site request: %d", w.Code)
	}

	w := do("GET", "/api/cover?series=Akira", "", cookie)
	m, _, err := image.Decode(w.Body)
	if err != nil {
		t.Fatalf("cover: %d %v", w.Code, err)
	}
	if r, g, _, _ := m.At(10, 10).RGBA(); m.Bounds().Dx() != coverWidth || r < 0xf000 || g > 0x1000 {
		t.Errorf("cover is not the first page: %v, r %x g %x", m.Bounds(), r, g)
	}
	if w := do("GET", "/api/cover?series=Akira", "", cookie, "If-None-Match", w.Header().Get("ETag")); w.Code != http.StatusNotModified {
		t.Errorf("cover revalidation: %d", w.Code)
	}
	for _, s := range []string{"../..", "Pluto", "none"} { // Pluto's page is no real image
		if w := do("GET", "/api/cover?series="+s, "", cookie); w.Code != http.StatusNotFound {
			t.Errorf("cover of %s: %d", s, w.Code)
		}
	}

	if again, gen, err := newAuth(l.db, ""); err != nil || gen != "" || !again.check(password) {
		t.Errorf("the password did not survive a restart: %v", err)
	}
	if other, _, err := newAuth(l.db, "new"); err != nil || bytes.Equal(other.hash, a.hash) {
		t.Errorf("the password was not changed: %v", err)
	}
}

func TestDataFolderInsideLibraryIsRefused(t *testing.T) {
	root := t.TempDir()
	if _, err := openLibrary(root, filepath.Join(root, "data")); err == nil {
		t.Error("the index must never be written into the library")
	}
}

func TestFrontCover(t *testing.T) {
	for _, c := range []struct{ page, want image.Rectangle }{
		{image.Rect(0, 0, 800, 1200), image.Rect(0, 0, 800, 1200)},
		{image.Rect(0, 0, 1450, 1000), image.Rect(4, 0, 685, 1000)},   // front, spine, back
		{image.Rect(0, 0, 2050, 1000), image.Rect(304, 0, 985, 1000)}, // with both flaps
		{image.Rect(0, 0, 1010, 1000), image.Rect(0, 0, 681, 1000)},
	} {
		if got := frontCover(c.page); got != c.want {
			t.Errorf("%v: got %v, want %v", c.page, got, c.want)
		}
	}
}
