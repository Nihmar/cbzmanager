package main

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
)

//go:embed all:web/dist
var dist embed.FS

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
}

func newHandler(l *Library, a *Auth) http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/library", func(w http.ResponseWriter, r *http.Request) {
		series, err := l.Series()
		if err != nil {
			fail(w, r, err)
			return
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"root": l.root, "series": series, "scanning": l.scanning, "last": l.last, "error": l.lastErr,
		})
	})
	api.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) {
		go l.scanAndLog()
		w.WriteHeader(http.StatusAccepted)
	})
	api.HandleFunc("GET /api/cover", func(w http.ResponseWriter, r *http.Request) {
		jpg, etag, err := l.Cover(r.URL.Query().Get("series"))
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				log.Printf("cover of %q: %v", r.URL.Query().Get("series"), err)
			}
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(jpg)
	})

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
