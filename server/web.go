package main

import (
	"compress/gzip"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed all:web/dist
var dist embed.FS

// userError is a mistake of the caller, named by a code the interface translates.
type userError string

func (e userError) Error() string { return string(e) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var user userError
	status, code := http.StatusInternalServerError, err.Error()
	switch {
	case errors.As(err, &user):
		status, code = http.StatusBadRequest, string(user)
	case errors.Is(err, errForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, sql.ErrNoRows), errors.Is(err, errNoPage):
		status, code = http.StatusNotFound, "notfound"
	case errors.Is(err, fs.ErrExist):
		status, code = http.StatusConflict, "exists"
	case errors.Is(err, fs.ErrPermission):
		code = "permission"
	default:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	}
	writeJSON(w, status, map[string]string{"error": code})
}

// compressed shrinks a text on its way: a list of a thousand series becomes ten
// times smaller. Not for files, pictures and live events.
func compressed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h(w, r)
			return
		}
		z := &gzipWriter{ResponseWriter: w}
		h(z, r)
		if z.gz != nil {
			z.gz.Close()
		}
	}
}

type gzipWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

func (z *gzipWriter) WriteHeader(status int) {
	h := z.Header()
	kind, _, _ := strings.Cut(h.Get("Content-Type"), ";")
	if status == http.StatusOK && slices.Contains([]string{"application/json", "text/javascript", "text/css", "text/html"}, kind) {
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		h.Set("Vary", "Accept-Encoding")
		z.gz, _ = gzip.NewWriterLevel(z.ResponseWriter, gzip.BestSpeed)
	}
	z.ResponseWriter.WriteHeader(status)
}

func (z *gzipWriter) Write(p []byte) (int, error) {
	if z.gz != nil {
		return z.gz.Write(p)
	}
	return z.ResponseWriter.Write(p)
}

// reply turns a function into a JSON endpoint.
func reply(f func(*http.Request) (any, error)) http.HandlerFunc {
	return compressed(func(w http.ResponseWriter, r *http.Request) {
		v, err := f(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		if v == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
}

func readJSON[T any](r *http.Request) (v T, err error) {
	if json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&v) != nil {
		err = userError("badrequest")
	}
	return v, err
}

// queryPath is the path parameter, checked against the allowed folders.
func (a *App) queryPath(r *http.Request) (string, error) {
	return a.resolve(r.URL.Query().Get("path"))
}

type archivePage struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func (a *App) routes(api *http.ServeMux, auth *Auth) {
	api.HandleFunc("GET /api/library", reply(func(*http.Request) (any, error) {
		s := a.Settings()
		// Before the series: a scan that ends in between must not look finished
		// beside the list it found.
		a.mu.Lock()
		out := map[string]any{"libraries": s.Libraries, "perVolume": s.PerVolume,
			"scanning": a.scanning, "last": a.last, "error": a.lastErr}
		a.mu.Unlock()
		var err error
		out["series"], err = a.Series()
		return out, err
	}))
	api.HandleFunc("GET /api/shelf", reply(func(r *http.Request) (any, error) { return a.shelves(r.URL.Query().Get("path")) }))
	api.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) {
		go a.scanAndLog()
		w.WriteHeader(http.StatusAccepted)
	})
	api.HandleFunc("POST /api/libraries", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[struct{ Path string }](r)
		if err != nil {
			return nil, err
		}
		p, err := a.resolve(in.Path)
		if err != nil {
			return nil, err
		}
		if err := a.addLibrary(p); err != nil {
			return nil, err
		}
		go a.scanAndLog()
		return nil, nil
	}))
	api.HandleFunc("DELETE /api/libraries", reply(func(r *http.Request) (any, error) {
		return nil, a.removeLibrary(r.URL.Query().Get("path"))
	}))

	jpeg := func(get func(*http.Request) ([]byte, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			jpg, err := get(r)
			if err != nil {
				// A damaged page is normal here and shows as a placeholder.
				w.Header().Set("Cache-Control", "no-store")
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			cacheFor(w, r)
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write(jpg)
		}
	}
	api.HandleFunc("GET /api/cover", jpeg(func(r *http.Request) ([]byte, error) {
		p, err := a.coverFile(r.URL.Query().Get("path"))
		if err != nil {
			return nil, err
		}
		return a.Thumb(p, coverPage)
	}))
	api.HandleFunc("GET /api/thumb", jpeg(func(r *http.Request) ([]byte, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if err != nil || n < coverPage {
			return nil, errNoPage
		}
		return a.Thumb(p, n)
	}))

	api.HandleFunc("GET /api/folder", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		files, dirs, err := a.readFolder(p, r.URL.Query().Has("quick"))
		if err != nil {
			return nil, err
		}
		inLibrary := slices.ContainsFunc(a.Settings().Libraries, func(l string) bool { return l != p && inside(l, p) })
		if !inLibrary && len(files) > 0 {
			a.remember(p)
		}
		up := filepath.Dir(p) // the folder to go back to, "" for the library
		if !inLibrary || slices.Contains(a.Settings().Libraries, up) {
			up = ""
		}
		direction, err := a.direction(a.seriesDir(filepath.Join(p, "x")))
		return map[string]any{"name": filepath.Base(p), "up": up, "path": p, "files": files, "dirs": dirs, "inLibrary": inLibrary, "direction": direction}, err
	}))
	api.HandleFunc("DELETE /api/folder", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		return nil, a.discardFolder(p)
	}))
	api.HandleFunc("GET /api/browse", reply(func(r *http.Request) (any, error) { return a.browse(r.URL.Query().Get("path")) }))
	api.HandleFunc("GET /api/archive", reply(func(r *http.Request) (any, error) {
		p, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		return a.describe(p)
	}))
	api.HandleFunc("GET /api/page", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.queryPath(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if err != nil {
			fail(w, r, errNoPage)
			return
		}
		data, err := a.pageBytes(p, n)
		if err != nil {
			fail(w, r, err)
			return
		}
		a.sendImage(w, r, data)
	})
	api.HandleFunc("GET /api/download", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.queryPath(r)
		if err != nil || !isArchive(p) {
			fail(w, r, errors.Join(err, fs.ErrNotExist))
			return
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(p)}))
		w.Header().Set("Content-Type", mediaType(p))
		http.ServeFile(w, r, p)
	})
	api.HandleFunc("POST /api/upload", steady(reply(a.upload)))

	api.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		a.events(w, r, func() bool { return auth.valid(r) })
	})
	api.HandleFunc("GET /api/status", reply(func(*http.Request) (any, error) { return a.status() }))
	api.HandleFunc("POST /api/jobs", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[struct {
			Kind, Lane string
			Paths      []string
			Params     Params
		}](r)
		if err != nil {
			return nil, err
		}
		id, err := a.addJob(in.Kind, in.Lane, in.Paths, in.Params)
		return map[string]int64{"id": id}, err
	}))
	api.HandleFunc("GET /api/job", reply(a.jobDetails))
	api.HandleFunc("POST /api/job", reply(func(r *http.Request) (any, error) {
		q := r.URL.Query()
		if q.Get("id") == "all" {
			return nil, a.controlAll(q.Get("do"))
		}
		id, err := strconv.ParseInt(q.Get("id"), 10, 64)
		if err != nil {
			return nil, userError("badrequest")
		}
		return nil, a.control(id, q.Get("do"))
	}))

	api.HandleFunc("GET /api/merge", reply(a.mergePreview))
	api.HandleFunc("GET /api/merge/covers", reply(a.mergeCovers))
	api.HandleFunc("POST /api/merge", reply(a.startMerge))

	api.HandleFunc("GET /api/trash", reply(a.listTrash))
	api.HandleFunc("POST /api/trash", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[struct{ Paths []string }](r)
		if err != nil {
			return nil, err
		}
		files, err := a.expand(in.Paths, isArchive, "1")
		if err != nil {
			return nil, err
		}
		batch := newBatch()
		for _, p := range files {
			if err := a.discard(batch, "removed", p, "", false); err != nil {
				return nil, err
			}
		}
		return map[string]int{"files": len(files)}, nil
	}))
	api.HandleFunc("POST /api/trash/restore", reply(func(r *http.Request) (any, error) { return a.onTrash(r, a.restore) }))
	api.HandleFunc("DELETE /api/trash", reply(func(r *http.Request) (any, error) { return a.onTrash(r, a.purge) }))
	api.HandleFunc("POST /api/rename", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[struct{ Path, Name string }](r)
		if err != nil {
			return nil, err
		}
		p, err := a.resolve(in.Path)
		if err != nil {
			return nil, err
		}
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			p, err = a.renameFolder(p, in.Name)
		} else {
			p, err = a.rename(p, in.Name)
		}
		return map[string]string{"path": p}, err
	}))
	api.HandleFunc("POST /api/names", reply(a.previewNames))
	api.HandleFunc("GET /api/health", reply(func(*http.Request) (any, error) { return a.health() }))
	api.HandleFunc("POST /api/health/ignore", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[struct {
			Issue, Path string
			On          bool
		}](r)
		if err != nil {
			return nil, err
		}
		return nil, a.ignore(in.Issue, in.Path, in.On)
	}))
	api.HandleFunc("GET /api/webp", func(w http.ResponseWriter, r *http.Request) { // what a page would become
		p, err := a.queryPath(r)
		var data []byte
		if err == nil {
			n, _ := strconv.Atoi(r.URL.Query().Get("n"))
			data, err = a.pageBytes(p, n)
		}
		if err == nil {
			defer a.cpu.acquire(1)()
			q, _ := strconv.Atoi(r.URL.Query().Get("q"))
			data, err = encodeWebP(data, max(1, min(q, 100)))
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		cacheFor(w, r)
		w.Header().Set("Content-Type", "image/webp")
		w.Write(data)
	})

	api.HandleFunc("GET /api/settings", reply(func(*http.Request) (any, error) {
		return map[string]any{"settings": a.Settings(), "cpus": numCPU, "data": a.dataDir}, nil
	}))
	api.HandleFunc("PUT /api/settings", reply(func(r *http.Request) (any, error) {
		in := a.Settings() // an emptied field arrives as null and changes nothing
		if json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&in) != nil {
			return nil, userError("badrequest")
		}
		return nil, a.update(func(s *Settings) {
			in.Libraries, in.Recent = s.Libraries, s.Recent // these have their own endpoints
			*s = in
		})
	}))
	api.HandleFunc("POST /api/password", func(w http.ResponseWriter, r *http.Request) {
		in, err := readJSON[struct{ Old, New string }](r)
		if err == nil && !auth.check(in.Old) {
			err = userError("password")
		}
		if err == nil && len(in.New) < 8 {
			err = userError("shortpassword")
		}
		if err == nil {
			err = auth.set(a.db, in.New)
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		auth.setCookie(w, sessionLife)
		w.WriteHeader(http.StatusNoContent)
	})
}

const maxRows = 2000 // more than anybody reads in a table; the CSV has all

func (a *App) jobDetails(r *http.Request) (any, error) {
	id := r.URL.Query().Get("id")
	jobs, err := a.jobs(`id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, fs.ErrNotExist
	}
	limit := maxRows
	if r.URL.Query().Has("all") {
		limit = -1
	}
	items, err := a.items(`job = ? ORDER BY CASE state WHEN 'error' THEN 0 WHEN 'ok' THEN 1 ELSE 2 END, n LIMIT ?`, id, limit)
	if err != nil {
		return nil, err
	}
	type row struct {
		Path  string `json:"path"`
		State string `json:"state"`
		Result
	}
	rows := []row{}
	for _, i := range items {
		rows = append(rows, row{i.path, i.state, i.Result})
	}
	var saved int // originals that can still come back
	err = a.db.QueryRow(`SELECT COUNT(*) FROM trash WHERE batch = ? AND done = 1`, id).Scan(&saved)
	return map[string]any{"job": jobs[0], "items": rows, "saved": saved}, err
}

func (a *App) listTrash(r *http.Request) (any, error) {
	if batch := r.URL.Query().Get("batch"); batch != "" {
		rows, err := a.trashRows(`done = 1 AND batch = ?`, batch)
		type row struct {
			ID   int64  `json:"id"`
			Path string `json:"path"`
		}
		out := []row{}
		for _, t := range rows {
			out = append(out, row{t.id, t.path})
		}
		return out, err
	}
	groups, err := a.trashGroups()
	if err != nil {
		return nil, err
	}
	s := a.Settings()
	return map[string]any{"groups": groups, "days": s.TrashDays, "limitGB": s.TrashGB}, nil
}

// onTrash applies f to the trashed files chosen by batch or id, or to all.
func (a *App) onTrash(r *http.Request, f func(string, ...any) (int, error)) (any, error) {
	q := r.URL.Query()
	var n int
	var err error
	switch {
	case q.Get("id") != "":
		n, err = f(`id = ?`, q.Get("id"))
	case r.Method == "POST" && a.isMerge(q.Get("batch")):
		n, err = a.undoMerge(q.Get("batch"))
	case q.Get("batch") != "":
		n, err = f(`batch = ?`, q.Get("batch"))
	case q.Has("all"):
		n, err = f(`1`)
	default:
		return nil, userError("badrequest")
	}
	if err == nil && n == 0 && !q.Has("all") {
		err = fs.ErrNotExist
	}
	a.rev.Add(1)
	return map[string]int{"files": n}, err
}

func (a *App) isMerge(batch string) (yes bool) {
	a.db.QueryRow(`SELECT kind = 'merge' FROM jobs WHERE id = ?`, batch).Scan(&yes)
	return yes
}

func (a *App) remember(dir string) {
	if s := a.Settings(); len(s.Recent) > 0 && s.Recent[0] == dir {
		return
	}
	err := a.update(func(s *Settings) {
		s.Recent = append([]string{dir}, slices.DeleteFunc(s.Recent, func(d string) bool { return d == dir })...)
		s.Recent = s.Recent[:min(len(s.Recent), 8)]
	})
	if err != nil {
		log.Print(err)
	}
}

// browse lists the folders the server lets the user choose from.
func (a *App) browse(p string) (any, error) {
	type row struct {
		Folder
		Archives int `json:"archives"`
	}
	out := struct {
		Path   string `json:"path"`
		Parent string `json:"parent"`
		Dirs   []row  `json:"dirs"`
	}{Dirs: []row{}}
	if p == "" {
		for _, root := range slices.Compact(slices.Sorted(slices.Values(append(a.Settings().Libraries, a.allow...)))) {
			out.Dirs = append(out.Dirs, row{Folder{root, root}, 0})
		}
		return out, nil
	}
	p, err := a.resolve(p)
	if err != nil {
		return nil, err
	}
	out.Path = p
	if _, err := a.resolve(filepath.Dir(p)); err == nil && filepath.Dir(p) != p {
		out.Parent = filepath.Dir(p)
	}
	list, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out.Dirs = append(out.Dirs, row{Folder: Folder{e.Name(), filepath.Join(p, e.Name())}})
		}
	}
	counts, err := a.db.Query(`SELECT series, COUNT(*) FROM files WHERE root = ? GROUP BY series`, p)
	if err != nil {
		return nil, err
	}
	defer counts.Close()
	known := map[string]int{}
	for counts.Next() {
		var s string
		var n int
		if err := counts.Scan(&s, &n); err != nil {
			return nil, err
		}
		known[s] = n
	}
	for i := range out.Dirs {
		out.Dirs[i].Archives = known[out.Dirs[i].Path]
	}
	return out, nil
}

// describe lists the pages of an archive and its neighbours in the folder.
func (a *App) describe(p string) (any, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !isArchive(p) || !st.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	info, err := a.info(p, st)
	if err != nil {
		return nil, err
	}
	pages := []archivePage{}
	var direction Direction
	if ar, err := openArchive(p); err == nil {
		if direction, err = a.directionOf(p, ar); err != nil {
			log.Printf("direction of %s: %v", p, err)
		}
		for _, e := range ar.pages() {
			pages = append(pages, archivePage{strings.ToValidUTF8(e.name, "?"), e.size})
		}
		ar.Close()
	}
	var prev, next string
	names, _ := archiveNames(filepath.Dir(p))
	sortReading(names)
	if i := slices.Index(names, filepath.Base(p)); i >= 0 {
		if i > 0 {
			prev = filepath.Join(filepath.Dir(p), names[i-1])
		}
		if i+1 < len(names) {
			next = filepath.Join(filepath.Dir(p), names[i+1])
		}
	}
	read, err := a.reading(p)
	if err != nil {
		return nil, err
	}
	kind, number := classify(filepath.Base(p))
	return map[string]any{
		"file":  FileInfo{filepath.Base(p), p, kind, number, st.Size(), etagOf(st), false, read, info},
		"dir":   filepath.Dir(p),
		"pages": pages, "prev": prev, "next": next, "readonly": isCBR(p),
		"direction": direction,
	}, nil
}

func (a *App) pageBytes(p string, n int) ([]byte, error) {
	ar, err := openArchive(p)
	if err != nil {
		return nil, err
	}
	defer ar.Close()
	pages := ar.pages()
	if n < 0 || n >= len(pages) {
		return nil, errNoPage
	}
	return pages[n].bytes()
}

// sendImage serves a page as it is, except for the formats browsers lack.
func (a *App) sendImage(w http.ResponseWriter, r *http.Request, data []byte) {
	kind := http.DetectContentType(data)
	switch kind {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
		cacheFor(w, r)
		w.Header().Set("Content-Type", kind)
		w.Write(data)
		return
	}
	defer a.cpu.acquire(1)()
	m, _, err := decode(data)
	if err != nil {
		fail(w, r, userError(errText(err)))
		return
	}
	cacheFor(w, r)
	w.Header().Set("Content-Type", "image/png")
	(&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, m)
}

// cacheFor lets the browser keep an answer whose address carries the version.
func cacheFor(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
}

// A body that stops arriving for this long is given up.
var bodyPatience = 30 * time.Second

type steadyBody struct {
	io.ReadCloser
	conn *http.ResponseController
}

func (b steadyBody) Read(p []byte) (int, error) {
	b.conn.SetReadDeadline(time.Now().Add(bodyPatience))
	n, err := b.ReadCloser.Read(p)
	if err == nil || err == io.EOF { // or the server would wait for the rest before answering
		b.conn.SetReadDeadline(time.Time{})
	}
	return n, err
}

// steady is for the requests that hold memory while their body arrives.
func steady(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = steadyBody{r.Body, http.NewResponseController(w)}
		h(w, r)
	}
}

// upload stores an archive sent by the browser, by default in the work folder.
func (a *App) upload(r *http.Request) (any, error) {
	name, dir := r.URL.Query().Get("name"), r.URL.Query().Get("dir")
	if err := checkName(name); err != nil {
		return nil, err
	}
	if dir == "" {
		dir = a.uploads()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	dir, err := a.resolve(dir)
	if err != nil {
		return nil, err
	}
	_, limit := a.mem.inUse()
	if r.ContentLength < 0 || r.ContentLength > limit {
		return nil, userError("toolarge")
	}
	defer a.mem.acquire(r.ContentLength)()
	data := make([]byte, r.ContentLength)
	if _, err := io.ReadFull(r.Body, data); err != nil {
		return nil, userError("badrequest")
	}
	p := filepath.Join(dir, name)
	if err := a.create(p, data); err != nil {
		return nil, err
	}
	return map[string]string{"path": p, "dir": dir}, nil
}

func newHandler(app *App, a *Auth) http.Handler {
	api := http.NewServeMux()
	app.routes(api, a)
	app.editRoutes(api)
	app.readingRoutes(api)
	app.directionRoutes(api)
	app.bulkRoutes(api)
	app.copiesRoutes(api)
	app.tableRoutes(api)
	app.recipeRoutes(api)
	app.jacketRoutes(api)
	app.alikeRoutes(api)
	app.versusRoutes(api)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if !a.valid(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login"})
			return
		}
		api.ServeHTTP(w, r)
	})
	catalogue := app.opds(a, api)
	mux.Handle("/opds", catalogue)
	mux.Handle("/opds/", catalogue)
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Password string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
			return
		}
		if !a.check(in.Password) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "password"})
			return
		}
		a.setCookie(w, sessionLife)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		a.setCookie(w, 0)
		w.WriteHeader(http.StatusNoContent)
	})
	ui, err := fs.Sub(dist, "web/dist")
	if err != nil {
		panic(err) // the path is fixed at compile time
	}
	files := http.FileServerFS(ui)
	mux.HandleFunc("/", compressed(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") { // their names change with what they hold
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	}))

	guarded := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		guarded.ServeHTTP(w, r)
	})
}
