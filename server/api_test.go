package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/tiff"
)

// Every address that takes a path must check it, and all of them the session.
func TestEveryAddressIsGuarded(t *testing.T) {
	a, root := testLibrary(t)
	c := newClient(t, a)
	paths := []string{"GET folder", "DELETE folder", "GET browse", "GET archive", "GET page", "GET download", "GET merge", "GET merge/covers",
		"GET webp", "GET edit", "PUT edit", "DELETE edit", "POST edit/save", "POST edit/page", "POST edit/add", "POST edit/fetch",
		"GET edit/picture", "GET comicinfo", "PUT reading", "PUT direction", "GET sizes"}
	bodies := map[string]string{"POST libraries": `{"path":"/etc"}`, "POST jobs": `{"kind":"validate","paths":["/etc"]}`,
		"POST merge": `{"dir":"/etc"}`, "POST trash": `{"paths":["/etc"]}`, "POST rename": `{"path":"/etc","name":"x.cbz"}`,
		"POST reading": `{"paths":["/etc"],"state":"read"}`, "POST merge/all": `{"rows":[{"path":"/etc"}]}`}
	other := []string{"GET thumb", "GET library", "GET reading", "GET merge/all", "POST merge/look", "POST scan", "DELETE libraries", "GET cover", "POST upload", "GET events", "GET status", "GET job", "POST job",
		"GET fronts", "GET trash", "POST trash/restore", "DELETE trash", "GET health", "POST health/ignore", "GET settings", "PUT settings", "POST password", "GET images", "GET images/show"}

	for _, p := range paths {
		method, what, _ := strings.Cut(p, " ")
		c.do(method, what, with("path", "/etc", "n", "0"), `{}`, http.StatusForbidden)
		c.do(method, what, with("path", filepath.Join(root, "Akira", "..", "..")), `{}`, http.StatusForbidden)
	}
	for p, body := range bodies {
		method, what, _ := strings.Cut(p, " ")
		c.do(method, what, nil, body, http.StatusForbidden)
		c.do(method, what, nil, `{`, http.StatusBadRequest)
	}
	for _, what := range []string{"cover", "thumb"} { // shown as a placeholder
		c.do("GET", what, with("path", "/etc", "n", "0"), "", http.StatusNotFound)
	}
	c.do("POST", "upload", with("dir", "/etc", "name", "x.cbz"), "x", http.StatusForbidden)
	c.cookie = "cbzmanager=1.00"
	for _, p := range slices.Concat(paths, other, sortedNames(bodies)) {
		method, what, _ := strings.Cut(p, " ")
		c.do(method, what, with("path", root), bodies[p], http.StatusUnauthorized)
	}
}

func sortedNames(m map[string]string) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestLibraryEndpoints(t *testing.T) {
	a, root := testLibrary(t)
	c := newClient(t, a)
	c.do("POST", "scan", nil, "", http.StatusAccepted)
	for {
		if v := c.do("GET", "library", nil, "", 200); v["last"] != nil && v["scanning"] == false {
			if s := v["series"].([]any); len(s) != 2 || v["error"] != "" || v["perVolume"] != 7.0 {
				t.Errorf("%v", v)
			}
			break
		}
	}
	single := filepath.Join(t.TempDir(), "Single")
	writeCBZ(t, filepath.Join(single, "x.cbz"), map[string]string{"1.gif": gifPage})
	a.allow = []string{filepath.Dir(single)}

	// A folder opened by itself is remembered, those of a library are not.
	if v := c.do("GET", "folder", with("path", filepath.Join(root, "Akira")), "", 200); v["inLibrary"] != true || len(v["files"].([]any)) != 2 || len(v["dirs"].([]any)) != 1 {
		t.Errorf("%v", v)
	}
	for range 2 {
		if v := c.do("GET", "folder", with("path", single), "", 200); v["inLibrary"] != false || v["name"] != "Single" {
			t.Errorf("%v", v)
		}
	}
	if r := a.Settings().Recent; !slices.Equal(r, []string{single}) {
		t.Errorf("recent: %v", r)
	}
	for i := range 10 {
		a.remember(fmt.Sprint("/", i))
	}
	if r := a.Settings().Recent; len(r) != 8 || r[0] != "/9" {
		t.Errorf("recent: %v", r)
	}
	c.do("GET", "folder", with("path", filepath.Join(root, "Akira"), "quick", "1"), "", 200)
	c.do("GET", "folder", with("path", filepath.Join(root, "Nothing")), "", 404)
	names := func(path, series string) string {
		return fmt.Sprintf(`{"paths": [%q], "params": {"series": %q}}`, path, series)
	}
	c.do("POST", "names", nil, names(filepath.Join(root, "Akira", "Akira V001.cbz"), "Neo"), 200)
	c.do("POST", "names", nil, names(filepath.Join(root, "Akira", "Akira V001.cbz"), "../Neo"), 400)
	outside := filepath.Join(t.TempDir(), "S", "S - 1.cbz")
	writeCBZ(t, outside, nil)
	c.do("POST", "names", nil, names(outside, ""), 403)
	c.do("POST", "names", nil, "{", 400)

	// Choosing a folder.
	if v := c.do("GET", "browse", nil, "", 200); len(v["dirs"].([]any)) != 2 || v["path"] != "" {
		t.Errorf("starting points: %v", v)
	}
	v := c.do("GET", "browse", with("path", root), "", 200)
	if d := v["dirs"].([]any); v["parent"] != "" || len(d) != 2 || d[0].(map[string]any)["archives"] != 3.0 {
		t.Errorf("%v", v)
	}
	if v := c.do("GET", "browse", with("path", filepath.Join(root, "Akira")), "", 200); v["parent"] != root {
		t.Errorf("%v", v)
	}

	c.do("POST", "libraries", nil, `{"path":`+strconv.Quote(filepath.Dir(single))+`}`, 204)
	c.do("POST", "libraries", nil, `{"path":`+strconv.Quote(single)+`}`, 400)
	c.do("DELETE", "libraries", with("path", root), "", 204)
	if l := a.Settings().Libraries; !slices.Equal(l, []string{filepath.Dir(single)}) {
		t.Errorf("%v", l)
	}
	for { // the scan started by adding one
		a.mu.Lock()
		busy := a.scanning || a.last == nil
		a.mu.Unlock()
		if !busy {
			break
		}
	}
}

func TestArchiveEndpoints(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	c := newClient(t, a)
	var tif bytes.Buffer
	tiff.Encode(&tif, image.NewGray(image.Rect(0, 0, 5, 7)), nil)
	p := filepath.Join(root, "S", "S - 0002.cbz")
	writeCBZ(t, p, map[string]string{"1.png": photo(1), "2.tif": tif.String(), "3.jpg": "<html>", "x.txt": "x"})
	writeCBZ(t, filepath.Join(root, "S", "S - 0001.cbz"), map[string]string{"1.png": photo(1)})
	writeRAR(t, filepath.Join(root, "S", "S - 0003.cbr"), [][2]string{{"1.png", photo(1)}})

	v := c.do("GET", "archive", with("path", p), "", 200)
	if base := filepath.Join(root, "S", "S - 000"); len(v["pages"].([]any)) != 3 || v["prev"] != base+"1.cbz" || v["next"] != base+"3.cbr" || v["readonly"] != false {
		t.Errorf("%v", v)
	}
	if v := c.do("GET", "archive", with("path", filepath.Join(root, "S", "S - 0003.cbr")), "", 200); v["readonly"] != true || v["next"] != "" {
		t.Errorf("%v", v)
	}
	c.do("GET", "archive", with("path", filepath.Join(root, "S")), "", 404)

	// Formats that browsers lack arrive as PNG; what is no image is an error.
	w := c.request("GET", "page", with("path", p, "n", "1", "v", "1"), "")
	if m, f, err := image.Decode(w.Body); err != nil || f != "png" || m.Bounds().Dy() != 7 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("TIFF: %s %v %v", f, err, w.Header())
	}
	if v := c.do("GET", "page", with("path", p, "n", "2"), "", 400); v["error"] != "webpage" {
		t.Errorf("%v", v)
	}
	for _, n := range []string{"3", "-1", "x", ""} {
		c.do("GET", "page", with("path", p, "n", n), "", 404)
	}
	if w := c.request("GET", "webp", with("path", p, "n", "0", "q", "500"), ""); w.Header().Get("Content-Type") != "image/webp" || w.Body.Len() == 0 {
		t.Errorf("webp: %d %v", w.Code, w.Header())
	}
	c.do("GET", "webp", with("path", p, "n", "9"), "", 404)
	for _, n := range []string{"-2", "x", "2"} {
		c.do("GET", "thumb", with("path", p, "n", n), "", 404)
	}
	if w := c.request("GET", "download", with("path", p), ""); w.Body.String() != read(t, p) || !strings.Contains(w.Header().Get("Content-Disposition"), `"S - 0002.cbz"`) {
		t.Errorf("download: %d %v", w.Code, w.Header())
	}

	up := c.do("POST", "upload", with("name", "New.cbz", "dir", filepath.Join(root, "S")), "data", 200)
	if read(t, up["path"].(string)) != "data" || up["dir"] != filepath.Join(root, "S") {
		t.Errorf("%v", up)
	}
	r := httptest.NewRequest("POST", "/api/upload?name=y.cbz", strings.NewReader("x"))
	r.Header.Set("Cookie", c.cookie)
	for size, want := range map[int64]string{1 << 40: "toolarge", -1: "toolarge", 5: "badrequest"} {
		r.ContentLength = size
		w := httptest.NewRecorder()
		if c.h.ServeHTTP(w, r); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("upload of %d bytes: %d %s", size, w.Code, w.Body)
		}
	}
	if v := c.do("POST", "rename", nil, fmt.Sprintf(`{"path":%q,"name":"S - 0009.cbz"}`, p), 200); v["path"] != filepath.Join(root, "S", "S - 0009.cbz") {
		t.Errorf("%v", v)
	}
	c.do("POST", "rename", nil, fmt.Sprintf(`{"path":%q,"name":"S - 0001.cbz"}`, v["next"]), 400) // not the same type
	c.do("POST", "rename", nil, fmt.Sprintf(`{"path":%q,"name":"New.cbz"}`, filepath.Join(root, "S", "S - 0009.cbz")), 409)
}

func TestJobAndTrashEndpoints(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	c := newClient(t, a)
	dir := filepath.Join(root, "S")
	var original []string
	for i := range 3 {
		p := filepath.Join(dir, fmt.Sprintf("S - %04d.cbz", i+1))
		writeCBZ(t, p, map[string]string{"1.png": photo(i), "2.png": photo(i + 10)})
		original = append(original, read(t, p))
	}
	os.WriteFile(filepath.Join(dir, "S - 0004.cbz"), []byte("broken"), 0o644)
	post := func(body string) string {
		id := c.do("POST", "jobs", nil, body, 200)["id"].(float64)
		waitJob(t, a, int64(id))
		return fmt.Sprint(int64(id))
	}
	startLanes(t, a)
	id := post(fmt.Sprintf(`{"kind":"delete","paths":[%q],"params":{"pages":"1"}}`, dir))
	v := c.do("GET", "job", with("id", id), "", 200)
	items := v["items"].([]any)
	if first := items[0].(map[string]any); len(items) != 4 || first["state"] != "error" || first["note"] != "truncated" || v["saved"] != 3.0 {
		t.Errorf("%v", v)
	}
	if v := c.do("GET", "job", with("id", id, "all", "1"), "", 200); len(v["items"].([]any)) != 4 {
		t.Errorf("%v", v)
	}
	if v := c.do("GET", "status", nil, "", 200); v["version"] != version || len(v["recent"].([]any)) != 1 || len(v["active"].([]any)) != 0 {
		t.Errorf("%v", v)
	}
	c.do("GET", "job", with("id", "99"), "", 404)
	c.do("POST", "job", with("id", "x", "do", "pause"), "", 400)
	c.do("POST", "job", with("id", id, "do", "pause"), "", 404)
	c.do("POST", "job", with("id", id, "do", "dance"), "", 400)
	c.do("POST", "job", with("id", "all", "do", "dance"), "", 400)
	c.do("POST", "job", with("id", "all", "do", "cancel"), "", 204)
	c.do("POST", "jobs", nil, `{"kind":"cbr","paths":[`+strconv.Quote(dir)+`]}`, 400)

	// The failed file only, once it is repaired.
	writeCBZ(t, filepath.Join(dir, "S - 0004.cbz"), map[string]string{"1.png": photo(1), "2.png": photo(2)})
	c.do("POST", "job", with("id", id, "do", "retry"), "", 204)
	n, _ := strconv.ParseInt(id, 10, 64)
	waitJob(t, a, n)
	if j, _ := a.jobs(`id = ?`, id); j[0].Counts.OK != 4 || j[0].Counts.Errors != 0 {
		t.Errorf("%+v", j[0].Counts)
	}
	for i := range 4 {
		if got := names(t, filepath.Join(dir, fmt.Sprintf("S - %04d.cbz", i+1))); len(got) != 1 {
			t.Errorf("chapter %d: %v", i+1, got)
		}
	}

	trash := c.do("GET", "trash", nil, "", 200)
	if g := trash["groups"].([]any); len(g) != 1 || g[0].(map[string]any)["path"] != dir || g[0].(map[string]any)["files"] != 4.0 || trash["days"] != 30.0 {
		t.Errorf("%v", trash)
	}
	var rows []struct {
		ID   int64
		Path string
	}
	json.Unmarshal(c.request("GET", "trash", with("batch", id), "").Body.Bytes(), &rows)
	if len(rows) != 4 {
		t.Fatalf("%+v", rows)
	}
	one := slices.IndexFunc(rows, func(r struct {
		ID   int64
		Path string
	}) bool {
		return strings.HasSuffix(r.Path, "0001.cbz")
	})
	if v := c.do("POST", "trash/restore", with("id", fmt.Sprint(rows[one].ID)), "", 200); v["files"] != 1.0 || read(t, rows[one].Path) != original[0] {
		t.Errorf("one file: %v", v)
	}
	if v := c.do("POST", "trash/restore", with("batch", id), "", 200); v["files"] != 3.0 || read(t, filepath.Join(dir, "S - 0002.cbz")) != original[1] {
		t.Errorf("the rest: %v", v)
	}
	c.do("POST", "trash/restore", with("batch", id), "", 404)
	c.do("POST", "trash/restore", nil, "", 400)
	c.do("DELETE", "trash", nil, "", 400)

	if v := c.do("POST", "trash", nil, fmt.Sprintf(`{"paths":[%q]}`, dir), 200); v["files"] != 4.0 {
		t.Errorf("%v", v)
	}
	if l, _ := archiveNames(dir); len(l) != 0 {
		t.Errorf("%v", l)
	}
	if v := c.do("DELETE", "trash", with("all", "1"), "", 200); v["files"] != 8.0 { // four restored over, four by hand
		t.Errorf("%v", v)
	}
	if v := c.do("DELETE", "trash", with("all", "1"), "", 200); v["files"] != 0.0 {
		t.Errorf("an empty trash: %v", v)
	}
}

func TestMergeEndpoints(t *testing.T) {
	a, dir, _ := mergeFixture(t)
	c := newClient(t, a)
	preview := func(q ...string) map[string]any {
		return c.do("GET", "merge", with(append(q, "path", dir)...), "", 200)
	}
	for _, x := range []struct {
		want string
		q    []string
	}{
		{"[]", nil}, // seven per volume, and only six
		{"[6]", []string{"force", "true"}},
		{"[2 2 2]", []string{"per", "2"}},
		{"[4]", []string{"per", "4"}},
		{"[6]", []string{"per", "4", "force", "true"}},
		{"[2 2]", []string{"per", "2", "from", "2", "to", "5"}},
		{"[]", []string{"per", "2", "from", "9"}},
	} {
		if v := preview(x.q...); fmt.Sprint(v["sizes"]) != x.want && !(x.want == "[]" && v["sizes"] == nil) {
			t.Errorf("%v: %v", x.q, v["sizes"])
		}
	}
	if v := preview(); v["series"] != "S" || v["next"] != 1.0 || v["per"] != 7.0 || len(v["chapters"].([]any)) != 6 {
		t.Errorf("%v", v)
	}
	a.update(func(s *Settings) { s.PerVolume = 3 })
	if v := preview(); v["per"] != 3.0 {
		t.Errorf("the setting is not used: %v", v["per"])
	}
	if v := c.do("GET", "merge/covers", with("path", dir, "series", "S"), "", 200); len(v["covers"].([]any)) != 6 || v["sizes"] != nil {
		t.Errorf("%v", v)
	}

	start := func(want int, chapters, more string) map[string]any {
		t.Helper()
		return c.do("POST", "merge", nil, fmt.Sprintf(`{"dir":%q,"series":"S","chapters":[%s],%s}`, dir, chapters, more), want)
	}
	two := `"S - 0001.cbz","S - 0002.cbz"`
	start(400, `"S - 0001.cbz","S - 0099.cbz"`, `"sizes":[2]`)
	start(400, two, `"sizes":[3]`)
	start(400, two, `"sizes":[]`)
	start(400, two, `"sizes":[0,2]`)

	// One merge of a series at a time, and the pages know about it.
	first := start(200, two, `"sizes":[2],"sources":"keep"`)["id"]
	if v := start(400, `"S - 0003.cbz"`, `"sizes":[1]`); v["error"] != "merging" {
		t.Errorf("%v", v)
	}
	if v := preview(); v["job"] != first {
		t.Errorf("%v instead of %v", v["job"], first)
	}
	if v := c.do("GET", "status", nil, "", 200)["active"].([]any)[0].(map[string]any); v["params"].(map[string]any)["merge"] != nil || v["label"] != "S" {
		t.Errorf("%v", v)
	}
	c.do("POST", "job", with("id", fmt.Sprint(first), "do", "cancel"), "", 204)
	if v := preview(); v["job"] != 0.0 {
		t.Errorf("%v", v["job"])
	}
	startLanes(t, a)
	run := func(chapters, more string) string {
		id := int64(start(200, chapters, more)["id"].(float64))
		waitJob(t, a, id)
		return fmt.Sprint(id)
	}
	kept := run(two, `"sizes":[2],"sources":"keep"`)
	if l, _ := archiveNames(dir); len(l) != 7 || l[6] != "S V001.cbz" || slices.Contains(names(t, filepath.Join(dir, l[6])), comicInfoName) {
		t.Errorf("keep: %v", l)
	}
	if v := c.do("GET", "job", with("id", kept), "", 200); v["saved"] != 0.0 {
		t.Errorf("%v", v["saved"])
	}
	run(two, `"sizes":[2],"sources":"delete","info":true`)
	if l, _ := archiveNames(dir); len(l) != 6 || !slices.Contains(names(t, filepath.Join(dir, "S V002.cbz")), comicInfoName) {
		t.Errorf("delete: %v", l)
	}
	if g, _ := a.trashGroups(); len(g) != 0 {
		t.Errorf("deleted for good, yet in the trash: %+v", g)
	}
	trashed := run(`"S - 0003.cbz","S - 0004.cbz"`, `"sizes":[1,1]`)
	if v := c.do("POST", "trash/restore", with("batch", trashed), "", 200); v["files"] != 2.0 {
		t.Errorf("%v", v)
	}
	if l, _ := archiveNames(dir); !slices.Equal(l, []string{"S - 0003.cbz", "S - 0004.cbz", "S - 0005.cbz", "S - 0006.cbz", "S V001.cbz", "S V002.cbz"}) {
		t.Errorf("after undoing: %v", l)
	}
	empty := filepath.Join(filepath.Dir(dir), "Empty")
	os.Mkdir(empty, 0o755)
	if v := c.do("GET", "merge", with("path", empty), "", 200); v["series"] != "" || len(v["chapters"].([]any)) != 0 {
		t.Errorf("%v", v)
	}
}

func TestEditEndpoints(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	c := newClient(t, a)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.png": photo(1), "2.png": photo(2)})
	st, _ := os.Stat(p)
	etag := etagOf(st)
	q := with("path", p)

	if v := c.do("GET", "edit", q, "", 200); len(v) != 0 {
		t.Errorf("nothing was edited: %v", v)
	}
	c.do("PUT", "edit", q, fmt.Sprintf(`{"etag":%q,"state":{"pages":[1]}}`, etag), 204)
	if v := c.do("GET", "edit", q, "", 200); fmt.Sprint(v["state"]) != "map[pages:[1]]" || v["stale"] != false {
		t.Errorf("%v", v)
	}
	c.do("PUT", "edit", q, `{"etag":"old","state":{}}`, 204)
	if v := c.do("GET", "edit", q, "", 200); v["stale"] != true {
		t.Errorf("%v", v)
	}

	pictures := func(body string) (out []Picture) {
		w := c.request("POST", "edit/page", q, body)
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return out
	}
	half := pictures(`{"page":{"n":0},"change":{"percent":50}}`)[0]
	if half.Width != 30 || half.Height != 45 || half.Ext != ".png" {
		t.Errorf("%+v", half)
	}
	again := pictures(fmt.Sprintf(`{"page":{"picture":%d},"change":{"percent":200}}`, half.Picture))[0] // a change of a change
	if again.Width != 60 {
		t.Errorf("%+v", again)
	}
	c.do("POST", "edit/page", q, `{"page":{"n":7},"change":{"percent":50}}`, 404)
	c.do("POST", "edit/page", q, `{"page":{"picture":77},"change":{"percent":50}}`, 404)
	c.do("POST", "edit/page", q, `{"page":{"n":0},"change":{"percent":1e9}}`, 400)

	if v := c.do("POST", "edit/add", q, photo(5), 200); v["width"] != 60.0 {
		t.Errorf("%v", v)
	}
	c.do("POST", "edit/add", q, "no image", 400)
	id := with("path", p, "id", fmt.Sprint(half.Picture))
	if m, _, err := image.Decode(c.request("GET", "edit/picture", id, "").Body); err != nil || m.Bounds().Dx() != 30 {
		t.Errorf("picture: %v", err)
	}
	id.Set("small", "1")
	if w := c.request("GET", "edit/picture", id, ""); w.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("small picture: %d %v", w.Code, w.Header())
	}
	c.do("GET", "edit/picture", with("path", p, "id", "99"), "", 404)

	a.web = &internet{&http.Client{Transport: answers{"good.example": photo(9), "text.example": "hello"}}}
	if v := c.do("POST", "edit/fetch", q, `{"url":"https://good.example/a"}`, 200); v["height"] != 90.0 {
		t.Errorf("%v", v)
	}
	for u, code := range map[string]string{"https://text.example": "notimage", "https://gone.example": "unreachable", "ftp://x": "badaddress"} {
		if v := c.do("POST", "edit/fetch", q, `{"url":"`+u+`"}`, 400); v["error"] != code {
			t.Errorf("%s: %v", u, v)
		}
	}
	if w := c.request("GET", "images/show", url.Values{"url": {"https://good.example/a"}}, ""); w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("show: %d", w.Code)
	}
	c.do("GET", "images/show", url.Values{"url": {"https://gone.example"}}, "", 400)
	c.do("GET", "images", with("source", "nothing", "q", "x"), "", 400)
	c.do("GET", "images", with("source", "nothing", "q", "  "), "", 200)

	save := fmt.Sprintf(`{"etag":%%q,"pages":[{"picture":%d,"name":"1.png"},{"n":1,"name":"2.png"}],"permanent":true}`, half.Picture)
	c.do("POST", "edit/save", q, fmt.Sprintf(save, "old"), 400)
	c.do("POST", "edit/save", q, fmt.Sprintf(save, etag), 204)
	if b, _ := a.pageBytes(p, 0); len(b) != half.Size {
		t.Error("the changed page was not saved")
	}
	if g, _ := a.trashGroups(); len(g) != 0 {
		t.Error("the original was to be deleted for good")
	}
	if v := c.do("GET", "edit", q, "", 200); len(v) != 0 {
		t.Errorf("a saved edit is still pending: %v", v)
	}
	pictures(`{"page":{"n":0},"change":{"percent":50}}`)
	c.do("PUT", "edit", q, `{"etag":"x","state":{}}`, 204)
	c.do("DELETE", "edit", q, "", 204)
	for _, table := range []string{"edits", "pictures"} {
		var n int
		if a.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); n != 0 {
			t.Errorf("%d %s left after reverting", n, table)
		}
	}

	cbr := filepath.Join(root, "S", "S - 0002.cbr")
	writeRAR(t, cbr, [][2]string{{"1.png", photo(1)}})
	if v := c.do("POST", "edit/save", with("path", cbr), `{"pages":[{"n":0,"name":"1.png"}]}`, 400); v["error"] != "readonly" {
		t.Errorf("%v", v)
	}
}

func TestForgottenEditsAreDropped(t *testing.T) {
	a := testApp(t, t.TempDir())
	a.db.Exec(`INSERT INTO edits VALUES ('/old', '', '{}', 1), ('/new', '', '{}', unixepoch())`)
	a.db.Exec(`INSERT INTO pictures (path, time, data) VALUES ('/old', 1, 'x'), ('/new', 1, 'x'), ('/never saved', 1, 'x'), ('/just now', unixepoch(), 'x')`)
	if err := a.tidyEdits(); err != nil {
		t.Fatal(err)
	}
	var left string
	a.db.QueryRow(`SELECT group_concat(path, ' ') FROM (SELECT path FROM pictures ORDER BY path)`).Scan(&left)
	if left != "/just now /new" {
		t.Errorf("%q", left)
	}
}

func TestComicInfoEndpoint(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	c := newClient(t, a)
	file := func(name string, info string) string {
		p := filepath.Join(root, "S", name)
		m := map[string]string{"1.gif": gifPage}
		if info != "" {
			m["comicinfo.XML"] = info
		}
		writeCBZ(t, p, m)
		return p
	}
	first := file("S - 0001.cbz", "<ComicInfo><Writer>W</Writer></ComicInfo>")
	second, third := file("S - 0002.cbz", ""), file("S - 0003.cbz", "<oops")
	fourth, cbr := file("S - 0004.cbz", ""), filepath.Join(root, "S", "S - 0005.cbr")
	writeRAR(t, cbr, [][2]string{{"1.gif", gifPage}, {"ComicInfo.xml", "<ComicInfo><Title>T</Title></ComicInfo>"}})

	v := c.do("GET", "comicinfo", with("path", first), "", 200)
	if v["exists"] != true || v["bad"] != false || v["previous"] != nil || fmt.Sprint(v["fields"]) != "map[Writer:W]" || v["pages"] != 1.0 {
		t.Errorf("%v", v)
	}
	v = c.do("GET", "comicinfo", with("path", second), "", 200)
	if v["exists"] != false || fmt.Sprint(v["previous"]) != "map[Writer:W]" || v["previousName"] != "S - 0001.cbz" || fmt.Sprint(v["guess"]) != "map[Number:2 PageCount:1 Series:S]" {
		t.Errorf("%v", v)
	}
	if v = c.do("GET", "comicinfo", with("path", third), "", 200); v["exists"] != true || v["bad"] != true || v["xml"] != "<oops" {
		t.Errorf("%v", v)
	}
	if v = c.do("GET", "comicinfo", with("path", fourth), "", 200); v["previous"] != nil {
		t.Errorf("what cannot be read is no model: %v", v)
	}
	if v = c.do("GET", "comicinfo", with("path", cbr), "", 200); v["readonly"] != true || fmt.Sprint(v["fields"]) != "map[Title:T]" {
		t.Errorf("%v", v)
	}
	c.do("GET", "comicinfo", with("path", filepath.Join(root, "S", "none.cbz")), "", 404)
}

func TestFailures(t *testing.T) {
	for _, x := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("x: %w", userError("changed")), 400, "changed"},
		{errForbidden, 403, "forbidden"},
		{&fs.PathError{Op: "open", Path: "/secret", Err: fs.ErrNotExist}, 404, "notfound"},
		{errNoPage, 404, "notfound"},
		{fs.ErrExist, 409, "exists"},
		{&fs.PathError{Op: "open", Path: "/secret", Err: fs.ErrPermission}, 500, "permission"},
		{errors.New("anything else"), 500, "anything else"},
	} {
		w := httptest.NewRecorder()
		fail(w, httptest.NewRequest("GET", "/", nil), x.err)
		if want := fmt.Sprintf(`{"error":%q}`, x.code); w.Code != x.status || strings.TrimSpace(w.Body.String()) != want {
			t.Errorf("%v: %d %s", x.err, w.Code, w.Body)
		}
	}
}

func TestPassword(t *testing.T) {
	a := testApp(t, t.TempDir())
	auth, _, err := newAuth(a.db, "the first one")
	if err != nil {
		t.Fatal(err)
	}
	auth.failDelay = 0
	c := &client{t: t, app: a, auth: auth, h: newHandler(a, auth)}
	cookie := func(w *httptest.ResponseRecorder) string {
		s, _, _ := strings.Cut(w.Header().Get("Set-Cookie"), ";")
		return s
	}
	w := c.request("POST", "login", nil, `{"password":"the first one"}`)
	c.cookie = cookie(w)
	if h := w.Header().Get("Set-Cookie"); w.Code != 204 || !strings.Contains(h, "HttpOnly") || !strings.Contains(h, "SameSite=Strict") {
		t.Fatalf("login: %d %s", w.Code, h)
	}
	c.do("POST", "login", nil, `{`, 400)
	if v := c.do("POST", "password", nil, `{"old":"wrong","new":"long enough"}`, 400); v["error"] != "password" {
		t.Errorf("%v", v)
	}
	if v := c.do("POST", "password", nil, `{"old":"the first one","new":"short"}`, 400); v["error"] != "shortpassword" {
		t.Errorf("%v", v)
	}
	w = c.request("POST", "password", nil, `{"old":"the first one","new":"the second one"}`)
	if w.Code != 204 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	c.do("GET", "status", nil, "", 401) // the other browsers are out
	c.cookie = cookie(w)
	c.do("GET", "status", nil, "", 200) // this one is not
	if w := c.request("POST", "logout", nil, ""); w.Code != 204 || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("logout: %d %v", w.Code, w.Header())
	}
}

// An upload that stops half way must not keep the memory of the others.
func TestStalledUpload(t *testing.T) {
	defer func(d time.Duration) { bodyPatience = d }(bodyPatience)
	bodyPatience = 300 * time.Millisecond
	root := t.TempDir()
	a := testApp(t, root)
	a.mem.limit = 1000
	c := newClient(t, a)
	srv := httptest.NewServer(c.h)
	defer srv.Close()
	send := func(name string, size int) net.Conn {
		t.Helper()
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		fmt.Fprintf(conn, "POST /api/upload?name=%s HTTP/1.1\r\nHost: x\r\nCookie: %s\r\nContent-Length: %d\r\n\r\n", name, c.cookie, size)
		return conn
	}
	status := func(conn net.Conn) int {
		t.Helper()
		r, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode
	}
	stalled := send("a.cbz", 900)
	defer stalled.Close()
	stalled.Write([]byte("xx"))
	for used := int64(0); used == 0; used, _ = a.mem.inUse() {
		time.Sleep(time.Millisecond)
	}
	// Slow, but it goes on for longer than the patience.
	slow := send("b.cbz", 5)
	defer slow.Close()
	for range 5 {
		slow.Write([]byte("x"))
		time.Sleep(100 * time.Millisecond)
	}
	other := send("c.cbz", 500)
	defer other.Close()
	other.Write(make([]byte, 500))
	if got := status(other); got != 200 {
		t.Errorf("the next upload: %d", got)
	}
	if got := status(slow); got != 200 {
		t.Errorf("a slow upload: %d", got)
	}
	if got := status(stalled); got != 400 {
		t.Errorf("the stalled one: %d", got)
	}
}
