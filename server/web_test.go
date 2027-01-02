package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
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
	writeCBZ(t, filepath.Join(root, "Pluto", "Pluto - 0001.cbz"), map[string]string{"1.gif": "GIF89a"})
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

// client talks to the whole server as a browser that has logged in.
type client struct {
	t      *testing.T
	app    *App
	auth   *Auth
	h      http.Handler
	cookie string
}

func newClient(t *testing.T, a *App) *client {
	t.Helper()
	auth := &Auth{hash: []byte("any key")} // deriving one takes a while
	w := httptest.NewRecorder()
	auth.setCookie(w, time.Hour)
	cookie, _, _ := strings.Cut(w.Header().Get("Set-Cookie"), ";")
	return &client{t, a, auth, newHandler(a, auth), cookie}
}

func (c *client) request(method, what string, q url.Values, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/"+what+"?"+q.Encode(), strings.NewReader(body))
	r.Header.Set("Cookie", c.cookie)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}

// do checks the status and returns the JSON of the answer.
func (c *client) do(method, what string, q url.Values, body string, want int) (v map[string]any) {
	c.t.Helper()
	w := c.request(method, what, q, body)
	if w.Code != want {
		c.t.Fatalf("%s %s %v %s: %d instead of %d: %s", method, what, q, body, w.Code, want, w.Body)
	}
	json.Unmarshal(w.Body.Bytes(), &v)
	return v
}

// with builds a query from pairs of names and values.
func with(pairs ...string) url.Values {
	q := url.Values{}
	for i := 0; i < len(pairs); i += 2 {
		q.Set(pairs[i], pairs[i+1])
	}
	return q
}

func TestSettingsEndpoint(t *testing.T) {
	a, root := testLibrary(t)
	c := newClient(t, a)
	c.do("PUT", "settings", nil, `{"quality":60,"trashDays":10,"rescan":null,"libraries":[],"nightCheck":false}`, 204)
	want := defaultSettings()
	want.Libraries, want.Quality, want.TrashDays, want.NightCheck = []string{root}, 60, 10, false
	if got := a.Settings(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// Fields left empty keep their values, impossible ones are brought in range.
	c.do("PUT", "settings", nil, `{"quality":null,"trashDays":null,"perVolume":-3,"nightFrom":99,"cores":0,"memoryMB":1}`, 204)
	want.PerVolume, want.NightFrom, want.Cores, want.MemoryMB = 1, 23, 1, 256
	if got := a.Settings(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	c.do("PUT", "settings", nil, `nonsense`, 400)
	if v := c.do("GET", "settings", nil, "", 200)["settings"].(map[string]any); v["quality"] != 60.0 {
		t.Errorf("%v", v)
	}
	// They survive a restart.
	b, err := openApp(a.dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	if got := b.Settings(); !reflect.DeepEqual(got, want) {
		t.Errorf("after a restart: %+v", got)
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
		if got := frontCover(c.page, rightToLeft); got != c.want {
			t.Errorf("%v: got %v, want %v", c.page, got, c.want)
		}
	}
	// A western jacket is the mirror image of a Japanese one.
	if got, want := frontCover(image.Rect(0, 0, 1450, 1000), leftToRight), image.Rect(765, 0, 1446, 1000); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// A request under way when the server is asked to stop is finished first.
func TestStopping(t *testing.T) {
	a := testApp(t, t.TempDir())
	c := newClient(t, a)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- a.serve(ctx, ln, c.h) }()

	body, send := io.Pipe()
	r, _ := http.NewRequest("POST", "http://"+ln.Addr().String()+"/api/upload?name=x.cbz", body)
	r.ContentLength = 4
	r.Header.Set("Cookie", c.cookie)
	status := make(chan int, 1)
	go func() {
		w, err := http.DefaultClient.Do(r)
		if err != nil {
			status <- 0
			return
		}
		w.Body.Close()
		status <- w.StatusCode
	}()
	send.Write([]byte("ab"))
	for { // until the server has begun
		if _, err := os.Stat(a.uploads()); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-stopped:
		t.Fatalf("stopped in the middle of a request: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	send.Write([]byte("cd"))
	send.Close()
	if s := <-status; s != 200 {
		t.Errorf("upload: %d", s)
	}
	if err := <-stopped; err != nil {
		t.Error(err)
	}
	if got := read(t, filepath.Join(a.uploads(), "x.cbz")); got != "abcd" {
		t.Errorf("%q", got)
	}
}

// The page may show pictures it has fetched itself, as "Try on a page" does.
func TestHeaders(t *testing.T) {
	c := newClient(t, testApp(t, t.TempDir()))
	h := c.request("GET", "status", nil, "").Header()
	if p := h.Get("Content-Security-Policy"); !strings.Contains(p, "default-src 'self';") || !strings.Contains(p, "img-src 'self' blob:;") || strings.Contains(p, "unsafe") {
		t.Errorf("policy: %s", p)
	}
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("Cache-Control") != "no-store" {
		t.Errorf("%v", h)
	}
}

// Texts travel compressed for who can read them, and the browser keeps the files
// of the interface whose names change with what they hold.
func TestCompressedAndKept(t *testing.T) {
	c := newClient(t, testApp(t, t.TempDir()))
	get := func(path, accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Cookie", c.cookie)
		r.Header.Set("Accept-Encoding", accept)
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, r)
		return w
	}
	plain, small := get("/api/settings", ""), get("/api/settings", "gzip, br")
	if plain.Code != 200 || plain.Header().Get("Content-Encoding") != "" || small.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("%d %v %v", plain.Code, plain.Header(), small.Header())
	}
	z, err := gzip.NewReader(small.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(z); err != nil || string(got) != plain.Body.String() {
		t.Errorf("%v: %q", err, got)
	}
	if w := get("/api/folder?path=/nowhere", "gzip"); w.Code < 400 || w.Header().Get("Content-Encoding") != "" || !strings.Contains(w.Body.String(), "error") {
		t.Errorf("%d %v %q", w.Code, w.Header(), w.Body)
	}
	if h := get("/assets/x.js", "").Header(); strings.Contains(h.Get("Cache-Control"), "immutable") {
		t.Errorf("a missing file is kept: %v", h)
	}
	if h := get("/", "gzip").Header(); h.Get("Cache-Control") != "no-cache" {
		t.Errorf("%v", h)
	}
}

func TestEventsEndWithTheSession(t *testing.T) {
	a := testApp(t, t.TempDir())
	c := newClient(t, a)
	srv := httptest.NewServer(c.h)
	defer srv.Close()
	r, _ := http.NewRequest("GET", srv.URL+"/api/events", nil)
	r.Header.Set("Cookie", c.cookie)
	w, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Body.Close()
	lines := bufio.NewScanner(w.Body)
	next := func() string {
		for lines.Scan() {
			if lines.Text() != "" {
				return lines.Text()
			}
		}
		return ""
	}
	if got := next(); !strings.HasPrefix(got, `data: {"active":[],`) {
		t.Fatalf("first message: %q", got)
	}
	a.changes.Add(1)
	if got := next(); !strings.Contains(got, `"changes":1`) {
		t.Errorf("second message: %q", got)
	}
	c.auth.mu.Lock()
	c.auth.hash = []byte("another key")
	c.auth.mu.Unlock()
	a.changes.Add(1)
	if got := next(); got != "" {
		t.Errorf("after the password changed: %q", got)
	}
}
