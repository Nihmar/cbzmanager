package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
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
	if err := os.Symlink(l.dataDir, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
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

	for _, u := range []string{"/api/library", "/api/cover?path=" + root + "/Akira", "/api/nothing"} {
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

	w := do("GET", "/api/cover?path="+root+"/Akira", "", cookie)
	m, _, err := image.Decode(w.Body)
	if err != nil {
		t.Fatalf("cover: %d %v", w.Code, err)
	}
	if r, g, _, _ := m.At(10, 10).RGBA(); m.Bounds().Dx() != thumbWidth || r < 0xf000 || g > 0x1000 {
		t.Errorf("cover is not the first page: %v, r %x g %x", m.Bounds(), r, g)
	}
	akira := root + "/Akira/Akira V001.cbz"
	for u, want := range map[string]int{
		"/api/cover?path=" + root + "/Pluto":              404, // its page is no real image
		"/api/thumb?n=1&path=" + akira:                    200,
		"/api/thumb?n=2&path=" + akira:                    404,
		"/api/page?n=0&path=" + akira:                     200,
		"/api/archive?path=" + akira:                      200,
		"/api/download?path=" + akira:                     200,
		"/api/folder?path=" + root + "/Akira":             200,
		"/api/folder?path=" + root + "/Akira/../../..":    403,
		"/api/folder?path=/etc":                           403,
		"/api/folder?path=Akira":                          403,
		"/api/folder?path=" + root + "/.Trash-1000":       403,
		"/api/download?path=" + root + "/2026_errors.txt": 404,
		"/api/page?n=0&path=" + root + "/link/index.db":   403, // a link out of the library
		"/api/browse?path=":                               200,
		"/api/browse?path=" + filepath.Dir(root):          403,
	} {
		if w := do("GET", strings.ReplaceAll(u, " ", "%20"), "", cookie); w.Code != want {
			t.Errorf("%s: %d instead of %d: %s", u, w.Code, want, w.Body)
		}
	}
	if w := do("GET", "/api/page?n=0&path="+strings.ReplaceAll(akira, " ", "%20"), "", cookie); w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("page type: %s", w.Header().Get("Content-Type"))
	}

	var zipped bytes.Buffer
	zipped.WriteString("anything")
	if w := do("POST", "/api/upload?name=New%20V001.cbz", zipped.String(), cookie); w.Code != 200 {
		t.Errorf("upload: %d %s", w.Code, w.Body)
	}
	if w := do("POST", "/api/upload?name=New%20V001.cbz", zipped.String(), cookie); w.Code != http.StatusConflict {
		t.Errorf("upload over an existing file: %d", w.Code)
	}
	for _, name := range []string{"..%2Fx.cbz", "x.txt", ".cbz", ".x.cbz"} {
		if w := do("POST", "/api/upload?name="+name, "x", cookie); w.Code != http.StatusBadRequest {
			t.Errorf("upload of %s: %d", name, w.Code)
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
	a, err := openApp(filepath.Join(root, "data"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if a.addLibrary(root) == nil {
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
