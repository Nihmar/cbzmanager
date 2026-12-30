package main

import (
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

// reply turns a function into a JSON endpoint.
func reply(f func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
	}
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
		series, err := a.Series()
		if err != nil {
			return nil, err
		}
		s := a.Settings()
		a.mu.Lock()
		defer a.mu.Unlock()
		return map[string]any{"libraries": s.Libraries, "series": series, "perVolume": s.PerVolume,
			"scanning": a.scanning, "last": a.last, "error": a.lastErr}, nil
	}))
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
		files, dirs, err := a.readFolder(p)
		if err != nil {
			return nil, err
		}
		inLibrary := slices.ContainsFunc(a.Settings().Libraries, func(l string) bool { return l != p && inside(l, p) })
		if !inLibrary && len(files) > 0 {
			a.remember(p)
		}
		return map[string]any{"name": filepath.Base(p), "path": p, "files": files, "dirs": dirs, "inLibrary": inLibrary}, nil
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
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeFile(w, r, p)
	})
	api.HandleFunc("POST /api/upload", reply(a.upload))

	api.HandleFunc("GET /api/settings", reply(func(*http.Request) (any, error) {
		return map[string]any{"settings": a.Settings(), "cpus": numCPU, "data": a.dataDir}, nil
	}))
	api.HandleFunc("PUT /api/settings", reply(func(r *http.Request) (any, error) {
		in, err := readJSON[Settings](r)
		if err != nil {
			return nil, err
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
	if ar, err := openArchive(p); err == nil {
		for _, e := range ar.pages() {
			pages = append(pages, archivePage{strings.ToValidUTF8(e.name, "?"), e.size})
		}
		ar.Close()
	}
	var prev, next string
	list, _ := os.ReadDir(filepath.Dir(p))
	list = slices.DeleteFunc(list, func(e fs.DirEntry) bool { return e.IsDir() || !isArchive(e.Name()) || strings.HasPrefix(e.Name(), ".") })
	for i, e := range list {
		if e.Name() != filepath.Base(p) {
			continue
		}
		if i > 0 {
			prev = filepath.Join(filepath.Dir(p), list[i-1].Name())
		}
		if i+1 < len(list) {
			next = filepath.Join(filepath.Dir(p), list[i+1].Name())
		}
	}
	kind, number := classify(filepath.Base(p))
	return map[string]any{
		"file":  FileInfo{filepath.Base(p), p, kind, number, st.Size(), etagOf(st), info},
		"dir":   filepath.Dir(p),
		"pages": pages, "prev": prev, "next": next, "readonly": isCBR(p),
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
	if err := writeNew(p, data); err != nil {
		return nil, err
	}
	a.touch(p)
	return map[string]string{"path": p, "dir": dir}, nil
}

func newHandler(app *App, a *Auth) http.Handler {
	api := http.NewServeMux()
	app.routes(api, a)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if !a.valid(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login"})
			return
		}
		api.ServeHTTP(w, r)
	})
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
	mux.Handle("/", http.FileServerFS(ui))

	guarded := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		guarded.ServeHTTP(w, r)
	})
}
