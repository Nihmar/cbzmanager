package main

import (
	"errors"
	"net/http"
	"path/filepath"
)

// The assembly table: pages that move between the archives of a folder. Every
// file is built in memory before the first one is written.

// TableFile is an archive as it should become. Without an Etag it is a new one;
// without pages it goes to the trash.
type TableFile struct {
	Name  string
	Etag  string
	Pages []struct {
		File string // the archive the page is in now
		N    int
	}
}

func (a *App) saveTable(dir string, files []TableFile) error {
	type output struct {
		path, etag string
		pages      []entry
		data       []byte
	}
	sources, paths := map[string]*source{}, []string{}
	closeAll := func() {
		for _, s := range sources {
			s.Close()
		}
	}
	defer closeAll()
	taken := map[string]bool{}
	var size int64
	for _, f := range files {
		if err := checkName(f.Name); err != nil || taken[f.Name] || f.Etag == "" && len(f.Pages) == 0 {
			return errors.Join(err, userError("badrequest"))
		}
		taken[f.Name] = true
		if f.Etag == "" {
			continue
		}
		p, err := a.resolve(filepath.Join(dir, f.Name))
		if err != nil {
			return err
		}
		if !isCBZ(p) {
			return userError("readonly")
		}
		s, err := openSource(p)
		if err != nil {
			return err
		}
		sources[f.Name] = s
		paths = append(paths, p)
		size += s.size
		if s.etag != f.Etag {
			return errChanged
		}
	}
	if len(sources) == 0 {
		return userError("badrequest")
	}
	defer a.mem.acquire(2 * size)()

	type place struct {
		file string
		n    int
	}
	used := map[place]bool{}
	pages := map[string][]entry{}
	for name, s := range sources {
		pages[name] = s.pages()
	}
	var out []output
	for _, f := range files {
		o := output{path: filepath.Join(dir, f.Name), etag: f.Etag}
		for _, p := range f.Pages {
			at := place{p.File, p.N}
			if p.N < 0 || p.N >= len(pages[p.File]) || used[at] {
				return userError("badrequest")
			}
			used[at] = true
			o.pages = append(o.pages, pages[p.File][p.N])
		}
		if len(o.pages) > 0 {
			s := sources[f.Name]
			if s == nil {
				s = &source{archive: &archive{}}
			}
			var err error
			if o.data, err = buildZip(s.rebuilt(o.pages, true)); err != nil {
				return err
			}
		}
		out = append(out, o)
	}
	closeAll() // some systems cannot rename an open file
	done := a.converted(paths)

	batch := newBatch()
	var created []string
	write := func() error {
		for _, o := range out {
			if o.etag == "" {
				if err := a.create(o.path, o.data); err != nil {
					return err
				}
				created = append(created, o.path)
			}
		}
		for _, o := range out {
			if o.etag != "" && o.data != nil {
				if err := a.replace(batch, "table", o.path, o.etag, o.data, false); err != nil {
					return err
				}
			}
		}
		for _, o := range out {
			if o.data == nil {
				if err := a.discard(batch, "table", o.path, o.etag, false); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := write(); err != nil { // all or nothing: the originals come back
		_, back := a.restore(`batch = ?`, batch)
		for _, p := range created {
			back = errors.Join(back, a.discard(batch, "undone", p, "", true))
		}
		return errors.Join(err, back)
	}
	for _, o := range out {
		if done && o.data != nil {
			a.setTried(o.path)
		}
	}
	return a.dropEdit(dir)
}

func (a *App) tableRoutes(api *http.ServeMux) {
	// The table waiting to be saved is an edit too, under the path of the folder.
	api.HandleFunc("POST /api/table", reply(func(r *http.Request) (any, error) {
		dir, err := a.queryPath(r)
		if err != nil {
			return nil, err
		}
		files, err := readJSON[[]TableFile](r)
		if err != nil {
			return nil, err
		}
		return nil, a.saveTable(dir, files)
	}))
}
