package main

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Two copies of a series, side by side: A is the one to keep, B lies in another
// folder. For every chapter or volume the better file ends in A.

// Version is one file of a copy. Width is that of a page in the middle, 0 when
// it cannot be read.
type Version struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Etag  string `json:"etag"`
	Size  int64  `json:"size"`
	Pages int    `json:"pages"`
	Width int    `json:"width"`
}

type Pair struct {
	Key string   `json:"key"` // "V001", "0001"
	A   *Version `json:"a,omitempty"`
	B   *Version `json:"b,omitempty"`
}

type Versus struct {
	Pairs []Pair   `json:"pairs"`
	Apart []string `json:"apart"` // CBR files and names that do not say what the file is
}

// Pick puts the file From, read as Etag, in the place of the one read as Old,
// or where there is none when Old is empty.
type Pick struct {
	From string `json:"from"`
	Etag string `json:"etag"`
	Old  string `json:"old"`
}

// numbered gives the CBZ files of a folder by what their names say they are.
func numbered(dir string) (byKey map[string]string, apart []string, err error) {
	names, err := archiveNames(dir)
	if err != nil {
		return nil, nil, err
	}
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = filepath.Join(dir, n)
	}
	byKey = map[string]string{}
	if len(paths) == 0 {
		return byKey, nil, nil
	}
	const series = "x"
	plan, err := planNames(paths, Params{Series: series})
	if err != nil {
		return nil, nil, err
	}
	for _, n := range plan {
		key := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(n.Name, filepath.Ext(n.Name)), series), " - ")
		if n.Note != "" && n.Note != "same" || !isCBZ(n.Path) {
			apart = append(apart, n.Path)
			continue
		}
		byKey[strings.TrimSpace(key)] = n.Path
	}
	return byKey, apart, nil
}

func (a *App) version(p string) (*Version, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	info, err := a.info(p, st)
	if err != nil {
		return nil, err
	}
	v := &Version{Path: p, Name: filepath.Base(p), Etag: etagOf(st), Size: st.Size(), Pages: info.Pages}
	known := p + "\n" + v.Etag
	if w, ok := a.widths.Load(known); ok {
		v.Width = w.(int)
		return v, nil
	}
	ar, err := openArchive(p)
	if err != nil {
		return v, nil // damaged: it shows without pages
	}
	defer ar.Close()
	pages := ar.pages()
	var some []entry
	for i := range min(5, len(pages)) {
		some = append(some, pages[(2*i+1)*len(pages)/(2*min(5, len(pages)))])
	}
	var widths []int
	for _, s := range pageSizes(ar, some) {
		if s[0] > 0 {
			widths = append(widths, s[0])
		}
	}
	if slices.Sort(widths); len(widths) > 0 {
		v.Width = widths[len(widths)/2]
	}
	a.widths.Store(known, v.Width)
	return v, nil
}

func (a *App) versus(first, second string) (*Versus, error) {
	if first == second {
		return nil, userError("badrequest")
	}
	inA, apart, err := numbered(first)
	if err != nil {
		return nil, err
	}
	inB, more, err := numbered(second)
	if err != nil {
		return nil, err
	}
	out := &Versus{Pairs: []Pair{}, Apart: append(append([]string{}, apart...), more...)}
	keys := map[string]bool{}
	for _, m := range []map[string]string{inA, inB} {
		for k := range m {
			keys[k] = true
		}
	}
	for k := range keys {
		out.Pairs = append(out.Pairs, Pair{Key: k})
	}
	slices.SortFunc(out.Pairs, func(x, y Pair) int { return strings.Compare(x.Key, y.Key) })
	errs := make([]error, len(out.Pairs))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for i := range out.Pairs {
		pair := &out.Pairs[i]
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			errs[i] = safely(func() (err error) {
				if p := inA[pair.Key]; p != "" {
					if pair.A, err = a.version(p); err != nil {
						return err
					}
				}
				if p := inB[pair.Key]; p != "" {
					pair.B, err = a.version(p)
				}
				return err
			})
		})
	}
	wg.Wait()
	return out, errors.Join(errs...)
}

// queuePicks takes the keys of the pairs whose B file goes into A. What the
// files are is worked out again here: the browser names no targets.
func (a *App) queuePicks(first, second string, chosen map[string]Pick, trashB bool) (int64, error) {
	inA, _, err := numbered(first)
	if err != nil {
		return 0, err
	}
	inB, _, err := numbered(second)
	if err != nil {
		return 0, err
	}
	names, err := archiveNames(first)
	if err != nil {
		return 0, err
	}
	series := mainSeries(names, first) // as its neighbours, or a merge leaves it out
	picks, targets := map[string]Pick{}, []string{}
	for key, c := range chosen {
		from, target := inB[key], inA[key]
		if from == "" || c.Etag == "" || (target == "") != (c.Old == "") {
			return 0, errChanged
		}
		if target == "" {
			name := series + " - " + key + ".cbz"
			if k, _ := classify("x " + key + ".cbz"); k == Volume {
				name = series + " " + key + ".cbz"
			}
			target = filepath.Join(first, name)
		}
		picks[target] = Pick{from, c.Etag, c.Old}
		targets = append(targets, target)
	}
	if len(targets) == 0 {
		return 0, userError("nofiles")
	}
	slices.Sort(targets)
	return a.enqueue("pick", "user", filepath.Base(first), targets, Params{Picks: picks, TrashSource: trashB})
}

func pickVersion(t *task, target string) (Result, error) {
	pick, ok := t.Picks[target]
	if !ok {
		return Result{}, userError("badrequest")
	}
	s, err := openSource(pick.From)
	if err != nil {
		return Result{}, err
	}
	pages := len(s.pages())
	s.Close()
	res := Result{Pages: pages, After: s.size}
	if s.etag != pick.Etag {
		return res, errChanged
	}
	if pages == 0 {
		return res, userError("noimages")
	}
	if st, err := os.Stat(target); err == nil {
		res.Before = st.Size()
	}
	defer t.mem.acquire(s.size)()
	data, err := os.ReadFile(pick.From)
	if err != nil {
		return res, err
	}
	done := t.converted([]string{pick.From})
	if pick.Old != "" {
		err = t.replace(t.job, "pick", target, pick.Old, data, false)
	} else if err = t.create(target, data); errors.Is(err, fs.ErrExist) && sameContent(target, sha256.Sum256(data)) == nil {
		err = nil // written before the job was interrupted
	}
	if err != nil {
		return res, err
	}
	if done {
		t.setTried(target)
	}
	if t.TrashSource {
		err = t.discard(t.job, "pick", pick.From, pick.Etag, false)
	}
	return res, err
}

func (a *App) versusRoutes(api *http.ServeMux) {
	folders := func(r *http.Request) (first, second string, err error) {
		if first, err = a.queryPath(r); err == nil {
			second, err = a.resolve(r.URL.Query().Get("with"))
		}
		return first, second, err
	}
	api.HandleFunc("GET /api/versus", reply(func(r *http.Request) (any, error) {
		first, second, err := folders(r)
		if err != nil {
			return nil, err
		}
		return a.versus(first, second)
	}))
	api.HandleFunc("POST /api/versus", reply(func(r *http.Request) (any, error) {
		first, second, err := folders(r)
		if err != nil {
			return nil, err
		}
		in, err := readJSON[struct {
			Picks map[string]Pick
			Trash bool
		}](r)
		if err != nil {
			return nil, err
		}
		id, err := a.queuePicks(first, second, in.Picks, in.Trash)
		return map[string]int64{"id": id}, err
	}))
}
