package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/jpeg"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// chapter is a file that can go into a volume.
type chapter struct {
	Name   string `json:"name"`
	Number int    `json:"number"` // specials are numbered after the last chapter
	kind   Kind
}

// seriesOf is the part of a chapter name before the rightmost " -".
func seriesOf(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	return strings.TrimSpace(base[:max(0, strings.LastIndex(base, " -"))])
}

// mergeSeries lists the series that have chapters among the names, sorted.
func mergeSeries(names []string) []string {
	var out []string
	for _, n := range names {
		if k, _ := classify(n); isCBZ(n) && (k == Chapter || k == Special) {
			out = append(out, seriesOf(n))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// collectChapters orders the chapters of a series by number, then by name;
// specials follow the regular ones.
func collectChapters(names []string, series string) []chapter {
	out := []chapter{}
	last := 0
	for _, n := range names {
		k, number := classify(n)
		if !isCBZ(n) || k != Chapter && k != Special || seriesOf(n) != series {
			continue
		}
		out = append(out, chapter{n, number, k})
		last = max(last, number)
	}
	order := func(a, b chapter) int { return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(a.Name, b.Name)) }
	slices.SortFunc(out, order)
	for i := range out {
		if out[i].kind == Special {
			last++
			out[i].Number = last
		}
	}
	slices.SortFunc(out, order)
	return out
}

// volumesOf counts the volumes a series has and finds the highest number. One
// that is there both as CBR and as CBZ counts once.
func volumesOf(names []string, series string) (count, highest int) {
	seen := map[int]bool{}
	for _, n := range names {
		if k, number := classify(n); k == Volume && strings.HasPrefix(n, series+" V") &&
			!strings.Contains(n[len(series)+2:], " ") {
			seen[number] = true
			highest = max(highest, number)
		}
	}
	return len(seen), highest
}

// MergeOptions choose how chapters are divided.
type MergeOptions struct {
	Per   float64 // chapters per volume; 0: from the volumes that exist
	Force bool    // leftovers join the last volume
	List  []int   // sizes of the volumes, instead of Per
	From  int
	To    int
}

// perVolume guesses the chapters per volume: those already merged, divided by
// the volumes they are in. Below 1, or without volumes, it is 7.
func perVolume(names []string, series string) float64 {
	volumes, _ := volumesOf(names, series)
	lowest := math.MaxInt
	for _, c := range collectChapters(names, series) {
		if c.kind == Chapter {
			lowest = min(lowest, c.Number)
		}
	}
	if volumes > 0 && lowest > 1 && lowest < math.MaxInt {
		if per := float64(lowest-1) / float64(volumes); per >= 1 {
			return per
		}
	}
	return 7
}

// divide says how many chapters each new volume gets, out of n. The rules,
// real division included, are those of TMergeService.Merge.
func divide(n int, per float64, o MergeOptions) (sizes []int) {
	if len(o.List) > 0 {
		for _, size := range o.List {
			if size <= 0 || size > n {
				break
			}
			sizes = append(sizes, size)
			n -= size
		}
		return sizes
	}
	total, size := int(float64(n)/per), int(per)
	for n > 0 && (o.Force || len(sizes) < total) {
		take := size
		if o.Force && (n < size || len(sizes)+1 >= total && total > 0) {
			take = n
		}
		if take > n {
			break
		}
		sizes = append(sizes, take)
		n -= take
	}
	return sizes
}

// Volume is one file a merge creates. Etags tell whether a chapter changed
// since the merge was planned.
type VolumePlan struct {
	Number   int      `json:"number"`
	Chapters []string `json:"chapters"` // paths
	Etags    []string `json:"etags"`
	First    int      `json:"first"`
	Last     int      `json:"last"`
}

// MergePlan is stored with the job: what was shown is what gets written.
type MergePlan struct {
	Series  string       `json:"series"`
	Info    bool         `json:"info"`
	Sources string       `json:"sources"` // trash, delete or keep
	Volumes []VolumePlan `json:"volumes"`
}

func archiveNames(dir string) ([]string, error) {
	list, err := os.ReadDir(dir)
	var out []string
	for _, e := range list {
		if !e.IsDir() && isArchive(e.Name()) && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out, err
}

// planMerge turns sizes into volumes, taking the chapters from index start on.
func planMerge(dir, series string, names []string, chapters []chapter, sizes []int) (*MergePlan, error) {
	_, highest := volumesOf(names, series)
	plan := &MergePlan{Series: series, Sources: "trash"}
	for _, size := range sizes {
		if size < 1 || size > len(chapters) {
			return nil, userError("badrequest")
		}
		highest++
		v := VolumePlan{Number: highest, First: chapters[0].Number, Last: chapters[size-1].Number}
		if chapters[0].kind == Special {
			v.First = 0
		}
		if chapters[size-1].kind == Special {
			v.Last = 0
		}
		for _, c := range chapters[:size] {
			p := filepath.Join(dir, c.Name)
			st, err := os.Stat(p)
			if err != nil {
				return nil, err
			}
			v.Chapters = append(v.Chapters, p)
			v.Etags = append(v.Etags, etagOf(st))
		}
		plan.Volumes = append(plan.Volumes, v)
		chapters = chapters[size:]
	}
	if len(plan.Volumes) == 0 {
		return nil, userError("fewchapters")
	}
	return plan, nil
}

func inRange(chapters []chapter, from, to int) []chapter {
	return slices.DeleteFunc(slices.Clone(chapters), func(c chapter) bool { return c.Number < from || c.Number > to })
}

func (plan *MergePlan) targets(dir string) (out []string) {
	for _, v := range plan.Volumes {
		out = append(out, filepath.Join(dir, fmt.Sprintf("%s V%03d.cbz", plan.Series, v.Number)))
	}
	return out
}

// damagedPages decodes every page of a chapter, unless that was done already. A
// merge copies pages as they are, so nothing else would notice a broken one, and
// afterwards the chapter it can be downloaded again for is gone.
func (t *task) damagedPages(p string) ([]Problem, error) {
	check := *t
	check.Params, check.progress = Params{Deep: true}, func(int, int) {}
	res, err := validate(&check, p)
	if errors.Is(err, errSkipped) {
		err = nil
	}
	var out []Problem
	for _, b := range res.Problems {
		b.Name = strings.TrimSuffix(filepath.Base(p)+": "+b.Name, ": ")
		out = append(out, b)
	}
	return out, err
}

// mergeVolume writes one volume. Its chapters are looked after later, when all
// the volumes are there.
func mergeVolume(t *task, target string) (Result, error) {
	v := t.Merge.Volumes[t.n]
	res := Result{Output: target, Changed: len(v.Chapters)}
	var pages []entry
	var open []*source
	defer func() {
		for _, s := range open {
			s.Close()
		}
	}()
	var size int64
	for i, p := range v.Chapters {
		s, err := openSource(p)
		if err != nil {
			return res, userError(filepath.Base(p) + ": " + codeOf(err)) // say which one
		}
		open = append(open, s)
		if s.etag != v.Etags[i] {
			return res, errChanged
		}
		own := s.pages()
		if len(own) == 0 {
			return res, userError(filepath.Base(p) + ": noimages")
		}
		bad, err := t.damagedPages(p)
		if err != nil {
			return res, err
		}
		res.Problems = append(res.Problems, bad...)
		pages = append(pages, own...)
		size += s.size
		t.progress(i+1, 2*len(v.Chapters))
	}
	if len(res.Problems) > 0 {
		return res, userError(res.Problems[0].Name + ": " + res.Problems[0].Error)
	}
	defer t.mem.acquire(size)()
	res.Before, res.Pages = size, len(pages)
	number(pages, padFor(len(pages)))
	if t.Merge.Info {
		pages = append(pages, volumeInfo(t.Merge.Series, v.Number, v.First, v.Last, len(pages)).entry())
	}
	data, err := buildZip(pages)
	if err != nil {
		return res, err
	}
	if t.ctx.Err() != nil {
		return res, t.ctx.Err()
	}
	res.After = int64(len(data))
	err = t.create(target, data)
	if errors.Is(err, fs.ErrExist) && sameContent(target, sha256.Sum256(data)) == nil {
		err = nil // written just before the server stopped
	}
	if err == nil && t.converted(v.Chapters) {
		t.setTried(target)
	}
	return res, err
}

// afterMerge ends a merge: either every volume exists and the chapters go, or
// the volumes go and the chapters stay. It may run again after a restart.
func afterMerge(a *App, j *Job, complete bool) error {
	plan := j.Params.Merge
	if !complete {
		items, err := a.items(`job = ? AND state = 'ok'`, j.ID)
		for _, i := range items {
			st, e := os.Stat(i.path)
			if errors.Is(e, fs.ErrNotExist) || e == nil && st.Size() != i.After {
				continue // gone, or no longer the file this job wrote
			}
			if e == nil {
				e = a.discard(j.ID, "undone", i.path, etagOf(st), true)
			}
			err = errors.Join(err, e)
		}
		if _, e := a.db.Exec(`UPDATE job_items SET state = 'skipped', result = '{"note":"undone"}' WHERE job = ? AND state = 'ok'`, j.ID); err == nil {
			err = e
		}
		if err == nil {
			err = userError("undone")
		}
		return err
	}
	if plan.Sources == "keep" {
		return nil
	}
	var err error
	for _, v := range plan.Volumes {
		for i, p := range v.Chapters {
			if e := a.discard(j.ID, "merge", p, v.Etags[i], plan.Sources == "delete"); e != nil && !errors.Is(e, fs.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("%s: %w", filepath.Base(p), e))
			}
		}
	}
	return err
}

// undoMerge brings the chapters of a finished merge back and moves the volumes
// it made to the trash, except those with chapters that are gone for good.
func (a *App) undoMerge(id string) (int, error) {
	jobs, err := a.jobs(`id = ? AND kind = 'merge'`, id)
	if err != nil || len(jobs) == 0 {
		return 0, errors.Join(err, fs.ErrNotExist)
	}
	n, err := a.restore(`batch = ?`, id)
	items, e := a.items(`job = ? AND state = 'ok'`, id)
	err = errors.Join(err, e)
	batch := newBatch()
	for _, i := range items {
		st, e := os.Stat(i.path)
		if e != nil || st.Size() != i.After {
			continue
		}
		if slices.ContainsFunc(jobs[0].Params.Merge.Volumes[i.n].Chapters, func(p string) bool { _, e := os.Stat(p); return e != nil }) {
			err = errors.Join(err, userError("volumekept"))
			continue
		}
		err = errors.Join(err, a.discard(batch, "undone", i.path, "", false))
	}
	return n, err
}

// covers grades how much the first page of each chapter looks like the cover of
// a volume, 0 being not at all. In a black and white series any colour tells a
// cover, however pale; where most chapters begin in colour it tells nothing. A
// picture that opens several chapters is a page of the translators.
func (a *App) covers(ctx context.Context, dir string, chapters []chapter) []int {
	grades, first := make([]int, len(chapters)), make([]string, len(chapters))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 16)
	for i, c := range chapters {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			jpg, err := a.Thumb(filepath.Join(dir, c.Name), coverPage)
			if err != nil {
				return
			}
			defer a.cpu.acquire(1)()
			if m, err := jpeg.Decode(bytes.NewReader(jpg)); err == nil {
				grades[i], first[i] = colourOf(m), string(jpg)
			}
		})
	}
	wg.Wait()
	return onlyCovers(grades, first)
}

func onlyCovers(grades []int, first []string) []int {
	coloured, times := 0, map[string]int{}
	for i, g := range grades {
		if g > 0 {
			coloured++
			times[first[i]]++
		}
	}
	out := make([]int, len(grades))
	if coloured*5 > len(grades)*2 {
		return out
	}
	for i, g := range grades {
		if times[first[i]] == 1 {
			out[i] = g
		}
	}
	return out
}

// suggest divides chapters where covers were found. Chapters may have coloured
// pages of their own: of two close to each other only one is believed, the
// first unless the other looks more like a cover.
func suggest(covers []int) (sizes []int) {
	const least = 3 // chapters in a volume
	starts, found := []int{0}, 0
	for i, c := range covers {
		if c == 0 {
			continue
		}
		found++
		last := len(starts) - 1
		switch {
		case len(covers)-i < least:
		case i-starts[last] >= least:
			starts = append(starts, i)
		case last > 0 && c > covers[starts[last]]:
			starts[last] = i
		}
	}
	if found < 2 || len(starts) == 1 {
		return nil
	}
	for i, s := range starts[1:] {
		sizes = append(sizes, s-starts[i])
	}
	return append(sizes, len(covers)-starts[len(starts)-1])
}

// usualSize is perVolume, or the number in the settings for a series that has
// no volumes yet.
func (a *App) usualSize(names []string, series string) float64 {
	if count, _ := volumesOf(names, series); count == 0 {
		return float64(a.Settings().PerVolume)
	}
	return perVolume(names, series)
}

// mergePreview answers with everything the merge page shows.
func (a *App) mergePreview(r *http.Request) (any, error) {
	dir, err := a.queryPath(r)
	if err != nil {
		return nil, err
	}
	names, err := archiveNames(dir)
	if err != nil {
		return nil, err
	}
	q := r.URL.Query()
	all := mergeSeries(names)
	series := q.Get("series")
	if series == "" && len(all) > 0 {
		series = mainSeries(names, dir)
	}
	chapters := collectChapters(names, series)
	count, highest := volumesOf(names, series)
	o := MergeOptions{Force: q.Get("force") == "true", From: 0, To: math.MaxInt}
	o.Per, _ = strconv.ParseFloat(q.Get("per"), 64)
	if n, err := strconv.Atoi(q.Get("from")); err == nil {
		o.From = n
	}
	if n, err := strconv.Atoi(q.Get("to")); err == nil {
		o.To = n
	}
	if o.Per < 1 {
		o.Per = a.usualSize(names, series)
	}
	busy, err := a.merging()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"job": busy[filepath.Join(dir, series)], // merging it right now
		"all": all, "series": series, "chapters": chapters, "volumes": count, "next": highest + 1,
		"per": o.Per, "sizes": divide(len(inRange(chapters, o.From, o.To)), o.Per, o),
	}, nil
}

func (a *App) mergeCovers(r *http.Request) (any, error) {
	dir, err := a.queryPath(r)
	if err != nil {
		return nil, err
	}
	names, err := archiveNames(dir)
	if err != nil {
		return nil, err
	}
	chapters := collectChapters(names, r.URL.Query().Get("series"))
	covers := a.covers(r.Context(), dir, chapters)
	return map[string]any{"covers": covers, "sizes": suggest(covers)}, nil
}

func (a *App) startMerge(r *http.Request) (any, error) {
	in, err := readJSON[struct {
		Dir, Series, Sources string
		Chapters             []string // names, as they were shown
		Sizes                []int
		Info                 bool
		Cores                int
	}](r)
	if err != nil {
		return nil, err
	}
	dir, err := a.resolve(in.Dir)
	if err != nil {
		return nil, err
	}
	names, err := archiveNames(dir)
	if err != nil {
		return nil, err
	}
	chapters := collectChapters(names, in.Series)
	chapters = slices.DeleteFunc(chapters, func(c chapter) bool { return !slices.Contains(in.Chapters, c.Name) })
	if len(chapters) != len(in.Chapters) {
		return nil, errChanged
	}
	plan, err := planMerge(dir, in.Series, names, chapters, in.Sizes)
	if err != nil {
		return nil, err
	}
	plan.Info = in.Info
	if in.Sources == "delete" || in.Sources == "keep" {
		plan.Sources = in.Sources
	}
	id, err := a.queueMerge(dir, plan, in.Cores)
	return map[string]int64{"id": id}, err
}

func (a *App) queueMerge(dir string, plan *MergePlan, cores int) (int64, error) {
	busy, err := a.merging()
	if err != nil {
		return 0, err
	}
	if busy[filepath.Join(dir, plan.Series)] != 0 {
		return 0, errMerging
	}
	return a.enqueue("merge", "user", plan.Series, plan.targets(dir), Params{Cores: cores, Merge: plan})
}

// end runs what a kind of job does after its last file, or when it is given up.
func (a *App) end(j *Job, complete bool) string {
	after := operations[j.Kind].after
	if after == nil {
		return ""
	}
	if err := after(a, j, complete); err != nil {
		log.Printf("job %d: %v", j.ID, err)
		return codeOf(err)
	}
	return ""
}
