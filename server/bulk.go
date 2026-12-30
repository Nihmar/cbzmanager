package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

// BulkRow proposes how to merge the chapters of one series.
type BulkRow struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Series   string `json:"series"`
	Chapters int    `json:"chapters"`
	Volumes  int    `json:"volumes"` // there already
	Next     int    `json:"next"`
	Sizes    []int  `json:"sizes"`
	Covers   string `json:"covers"` // found, none, or unknown when nobody looked yet
	Damaged  int    `json:"damaged"`
	Mark     string `json:"mark"` // of the chapters the proposal is about
}

// markOf changes when a chapter comes or goes.
func markOf(chapters []chapter) string {
	h := sha256.New()
	for _, c := range chapters {
		fmt.Fprintln(h, c.Name)
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:8])
}

// merging returns the folders a merge is waiting or running for.
func (a *App) merging() (map[string]bool, error) {
	busy := map[string]bool{}
	return busy, a.each2(`SELECT i.path, '' FROM job_items i JOIN jobs j ON j.id = i.job
		WHERE j.kind = 'merge' AND j.state IN ('queued', 'running', 'finishing', 'paused')`, func(p, _ string) {
		busy[filepath.Dir(p)] = true
	})
}

// bulkRows proposes a merge for every series with enough chapters. It uses the
// index only: looking into hundreds of folders would take a while.
func (a *App) bulkRows() ([]BulkRow, error) {
	busy, err := a.merging()
	if err != nil {
		return nil, err
	}
	names := map[string][]string{}
	damaged := map[string]map[string]bool{}
	if err := a.each2(`SELECT f.path, ifnull(problems, '[]') <> '[]' FROM files f LEFT JOIN info USING (path) ORDER BY f.path`, func(p, bad string) {
		dir, name := filepath.Split(p)
		dir = filepath.Clean(dir)
		names[dir] = append(names[dir], name)
		if bad == "1" {
			if damaged[dir] == nil {
				damaged[dir] = map[string]bool{}
			}
			damaged[dir][name] = true
		}
	}); err != nil {
		return nil, err
	}
	covers := map[string][]int{}
	if err := a.each2(`SELECT series, sizes FROM suggestions s
		WHERE chapters = (SELECT COUNT(*) FROM files WHERE series = s.series AND kind = 'chapter')`, func(series, js string) {
		var sizes []int
		json.Unmarshal([]byte(js), &sizes)
		covers[series] = sizes
	}); err != nil {
		return nil, err
	}

	least := a.Settings().PerVolume
	out := []BulkRow{}
	for dir, list := range names {
		// Subfolders are merged on their own page.
		if busy[dir] || a.seriesDir(filepath.Join(dir, "x")) != dir {
			continue
		}
		series := mainSeries(list, dir)
		chapters := collectChapters(list, series)
		if len(chapters) < least {
			continue
		}
		count, highest := volumesOf(list, series)
		r := BulkRow{Path: dir, Name: filepath.Base(dir), Series: series, Chapters: len(chapters), Volumes: count, Next: highest + 1,
			Covers: "unknown", Mark: markOf(chapters)}
		for _, c := range chapters {
			if damaged[dir][c.Name] {
				r.Damaged++
			}
		}
		sizes, looked := covers[dir]
		sum := 0
		for _, n := range sizes {
			sum += n
		}
		switch {
		case looked && sum == len(chapters):
			r.Covers, r.Sizes = "found", sizes
		default:
			if looked {
				r.Covers = "none"
			}
			r.Sizes = divide(len(chapters), a.usualSize(list, series), MergeOptions{})
		}
		if len(r.Sizes) > 0 {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b BulkRow) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// each2 runs f on the rows of a query with two columns.
func (a *App) each2(q string, f func(x, y string)) error {
	rows, err := a.db.Query(q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x, y string
		if err := rows.Scan(&x, &y); err != nil {
			return err
		}
		f(x, y)
	}
	return rows.Err()
}

// startBulk queues one merge for each series. One that changed since it was
// shown is left out and reported.
func (a *App) startBulk(r *http.Request) (any, error) {
	in, err := readJSON[struct {
		Info    bool
		Sources string
		Rows    []struct {
			Path, Mark string
			Sizes      []int
		}
	}](r)
	if err != nil {
		return nil, err
	}
	type failure struct {
		Name  string `json:"name"`
		Error string `json:"error"`
	}
	busy, err := a.merging()
	if err != nil {
		return nil, err
	}
	failed, queued := []failure{}, 0
	for _, row := range in.Rows {
		dir, err := a.resolve(row.Path)
		if err != nil {
			return nil, err
		}
		if err = errChanged; !busy[dir] {
			err = a.startOne(dir, row.Mark, row.Sizes, in.Info, in.Sources == "keep")
		}
		if err != nil {
			failed = append(failed, failure{filepath.Base(dir), codeOf(err)})
			continue
		}
		busy[dir] = true
		queued++
	}
	return map[string]any{"queued": queued, "failed": failed}, nil
}

func (a *App) startOne(dir, mark string, sizes []int, info, keep bool) error {
	names, err := archiveNames(dir)
	if err != nil {
		return err
	}
	series := mainSeries(names, dir)
	chapters := collectChapters(names, series)
	if markOf(chapters) != mark {
		return errChanged
	}
	plan, err := planMerge(dir, series, names, chapters, sizes)
	if err != nil {
		return err
	}
	plan.Info = info
	if keep {
		plan.Sources = "keep"
	}
	_, err = a.enqueue("merge", "user", plan.Series, plan.targets(dir), Params{Merge: plan})
	return err
}

func (a *App) bulkRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/merge/all", reply(func(*http.Request) (any, error) { return a.bulkRows() }))
	api.HandleFunc("POST /api/merge/all", reply(a.startBulk))
	api.HandleFunc("POST /api/merge/look", reply(func(*http.Request) (any, error) { // for covers, without waiting for the night
		n, err := a.queueCovers("user")
		if err == nil && n == 0 {
			err = userError("nofiles")
		}
		return map[string]int{"series": n}, err
	}))
}
