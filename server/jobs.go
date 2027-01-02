package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
)

const jobSchema = `
CREATE TABLE IF NOT EXISTS jobs (
  id INTEGER PRIMARY KEY, kind TEXT NOT NULL, label TEXT NOT NULL, params TEXT NOT NULL,
  lane TEXT NOT NULL,     -- 'user' runs at once, 'night' in the night hours
  state TEXT NOT NULL,    -- queued, running, finishing, paused, done, cancelled, forgotten
  priority INTEGER NOT NULL DEFAULT 0, created INTEGER NOT NULL,
  started INTEGER NOT NULL DEFAULT 0, finished INTEGER NOT NULL DEFAULT 0,
  counts TEXT NOT NULL DEFAULT '{}'
);
CREATE TABLE IF NOT EXISTS job_items (
  job INTEGER NOT NULL, n INTEGER NOT NULL, path TEXT NOT NULL,
  state TEXT NOT NULL DEFAULT '', -- '' to do, ok, skipped, error
  result TEXT NOT NULL DEFAULT '', PRIMARY KEY (job, n)
) WITHOUT ROWID;`

// Params are the options of every operation; each reads the ones it knows.
type Params struct {
	Cores       int    `json:"cores,omitempty"` // 0: whatever is free
	Permanent   bool   `json:"permanent,omitempty"`
	Deep        bool   `json:"deep,omitempty"`
	Force       bool   `json:"force,omitempty"`
	Quality     int    `json:"quality,omitempty"`
	Larger      bool   `json:"larger,omitempty"`   // replace pages even when WebP is not smaller
	Reencode    bool   `json:"reencode,omitempty"` // also pages that are WebP already
	KeepInfo    bool   `json:"keepInfo,omitempty"`
	KeepNames   bool   `json:"keepNames,omitempty"`
	WebP        bool   `json:"webp,omitempty"`
	TrashSource bool   `json:"trashSource,omitempty"`
	Overwrite   bool   `json:"overwrite,omitempty"`
	Pages       string `json:"pages,omitempty"`

	Cuts map[string]Cut `json:"cuts,omitempty"` // instead of Pages: other ones for each file

	Fields   map[string]string `json:"fields,omitempty"` // of ComicInfo.xml
	FromName bool              `json:"fromName,omitempty"`

	Series  string   `json:"series,omitempty"`  // standard names: what they begin with
	Titles  bool     `json:"titles,omitempty"`  // and whether titles stay
	Volumes bool     `json:"volumes,omitempty"` // chapters are whole volumes: "Series - 0001" becomes "Series V001"
	Names   []string `json:"names,omitempty"`   // one for each file

	Merge *MergePlan `json:"merge,omitempty"`

	Recipe *Recipe         `json:"recipe,omitempty"`
	Picks  map[string]Pick `json:"picks,omitempty"` // for each file of a copy, the one that takes its place
}

// Result is what an operation did to one file. Note is a code.
type Result struct {
	Note     string    `json:"note,omitempty"`
	Before   int64     `json:"before,omitempty"`
	After    int64     `json:"after,omitempty"`
	Pages    int       `json:"pages,omitempty"`
	Changed  int       `json:"changed,omitempty"` // pages converted, deleted…
	Output   string    `json:"output,omitempty"`  // file created, when not the source
	Problems []Problem `json:"problems,omitempty"`
}

// skipped marks a result that left the file alone.
var errSkipped = errors.New("skipped")

// task is what an operation gets to work with.
type task struct {
	*App
	Params
	ctx      context.Context
	job      int64
	n        int // which file of the job
	cores    *gate
	progress func(done, total int)
}

// core waits for one of the cores this job may use.
func (t *task) core() (release func()) {
	mine := t.cores.acquire(1)
	all := t.App.cpu.acquire(1)
	return func() { all(); mine() }
}

// each runs f for every index, as parallel as the cores allow, and returns the
// first error. It reports the progress of the task.
func (t *task) each(n int, f func(i int) error) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	done := 0
	t.progress(0, n)
	for i := range n {
		release := t.core()
		mu.Lock()
		stop := first != nil
		mu.Unlock()
		if t.ctx.Err() != nil || stop {
			release()
			break
		}
		wg.Go(func() {
			defer release()
			err := safely(func() error { return f(i) })
			mu.Lock()
			defer mu.Unlock()
			done++
			t.progress(done, n)
			if first == nil {
				first = err
			}
		})
	}
	wg.Wait()
	return errors.Join(first, t.ctx.Err())
}

// safely keeps one malformed file from stopping the server.
func safely(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic: %v\n%s", r, debug.Stack())
			err = userError("internal")
		}
	}()
	return f()
}

type operation struct {
	run     func(*task, string) (Result, error)
	accepts func(string) bool
	files   int // files worked on at once
	after   func(a *App, j *Job, complete bool) error
}

func isCBZ(p string) bool { return strings.EqualFold(filepath.Ext(p), ".cbz") }

var operations map[string]operation

func init() { // the functions refer back to the map
	operations = map[string]operation{
		"validate":  {run: validate, accepts: isArchive, files: 4},
		"webp":      {run: toWebP, accepts: isCBZ, files: 3},
		"cbr":       {run: fromCBR, accepts: isCBR, files: 4},
		"comicinfo": {run: stripInfo, accepts: isCBZ, files: 6},
		"delete":    {run: deletePages, accepts: isCBZ, files: 4, after: afterDelete},
		"metadata":  {run: writeInfo, accepts: isCBZ, files: 6},
		"recipe":    {run: applyRecipe, accepts: isCBZ, files: 2},
		"rename":    {run: renameFile, accepts: isArchive, files: 4},
		"merge":     {run: mergeVolume, files: 4, after: afterMerge},
		"covers":    {run: findCovers, files: 2},
		"signs":     {run: readSigns, accepts: isCBZ, files: 2, after: afterCopies},
		"pick":      {run: pickVersion, files: 2},
		"copies":    {run: lookCopies, files: 2, after: afterCopies},
	}
}

// Counts sums up a job.
type Counts struct {
	Total   int   `json:"total"`
	OK      int   `json:"ok"`
	Skipped int   `json:"skipped"`
	Errors  int   `json:"errors"`
	Before  int64 `json:"before"`
	After   int64 `json:"after"`

	Error string `json:"error,omitempty"` // of the job as a whole
}

func (c *Counts) add(state string, r Result) {
	switch state {
	case "ok":
		c.OK++
		c.Before += r.Before
		c.After += r.After
	case "skipped":
		c.Skipped++
	case "error":
		c.Errors++
	}
}

type current struct {
	Path  string `json:"path"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// Job is a job as the interface sees it.
type Job struct {
	ID       int64     `json:"id"`
	Kind     string    `json:"kind"`
	Label    string    `json:"label"`
	Params   Params    `json:"params"`
	Lane     string    `json:"lane"`
	State    string    `json:"state"`
	Created  int64     `json:"created"`
	Started  int64     `json:"started"`
	Finished int64     `json:"finished"`
	Counts   Counts    `json:"counts"`
	Current  []current `json:"current,omitempty"`
	Waiting  bool      `json:"waiting,omitempty"` // for the night or for the user's jobs
}

const jobColumns = `id, kind, label, params, lane, state, created, started, finished, counts`

func scanJob(row interface{ Scan(...any) error }) (*Job, error) {
	j := &Job{}
	var params, counts string
	if err := row.Scan(&j.ID, &j.Kind, &j.Label, &params, &j.Lane, &j.State, &j.Created, &j.Started, &j.Finished, &counts); err != nil {
		return nil, err
	}
	return j, errors.Join(json.Unmarshal([]byte(params), &j.Params), json.Unmarshal([]byte(counts), &j.Counts))
}

// live is a job being worked on.
type live struct {
	mu      sync.Mutex
	counts  Counts
	current map[int]current
	waiting bool
	cancel  context.CancelFunc
	done    chan struct{} // closed when the run is over
}

// begin registers a run of a job, after waiting for the end of the one before:
// "run now" moves a job to the other lane while files are being worked on.
func (a *App) begin(id int64, l *live) (end func()) {
	a.mu.Lock()
	for a.running[id] != nil {
		before := a.running[id].done
		a.mu.Unlock()
		<-before
		a.mu.Lock()
	}
	a.running[id] = l
	a.mu.Unlock()
	return func() {
		a.mu.Lock()
		delete(a.running, id)
		a.mu.Unlock()
		close(l.done)
	}
}

// expand turns the chosen files and folders into the archives they hold; of a
// folder in the index only those that match the condition.
func (a *App) expand(paths []string, accepts func(string) bool, only string) ([]string, error) {
	var out []string
	dirs := map[string]error{}
	for _, p := range paths {
		p = filepath.Clean(p)
		dir := filepath.Dir(p)
		err, known := dirs[dir]
		if !known {
			_, err = a.resolve(dir)
			if err != nil { // p may itself be a root
				_, err = a.resolve(p)
			}
			dirs[dir] = err
		}
		if err != nil {
			return nil, err
		}
		look := os.Lstat
		if slices.Contains(a.Settings().Libraries, p) {
			look = os.Stat // a library may be a link
		}
		st, err := look(p)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(filepath.Base(p), ".") || !st.IsDir() && !st.Mode().IsRegular() {
			return nil, errForbidden
		}
		if !st.IsDir() {
			out = append(out, p)
			continue
		}
		var found []string
		indexed := false
		rows, err := a.db.Query(`SELECT files.path, `+only+` FROM files LEFT JOIN info ON info.path = files.path
			WHERE root = ?1 OR series = ?1 ORDER BY series, kind DESC, number, files.path`, p)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var f string
			var match bool
			if err := rows.Scan(&f, &match); err != nil {
				rows.Close()
				return nil, err
			}
			indexed = true
			if match {
				found = append(found, f)
			}
		}
		rows.Close()
		if !indexed {
			files, err := walkSeries("", p)
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				found = append(found, f.path)
			}
		}
		out = append(out, found...)
	}
	seen := map[string]bool{} // a file and its folder may both be chosen
	return slices.DeleteFunc(out, func(p string) bool {
		again := seen[p]
		seen[p] = true
		return again || !accepts(p)
	}), nil
}

func (a *App) addJob(kind, lane string, paths []string, p Params) (int64, error) {
	op, ok := operations[kind]
	if !ok || op.accepts == nil {
		return 0, userError("badrequest")
	}
	only := "1"
	if kind == "webp" && !p.Reencode {
		only = unconverted
	}
	files, err := a.expand(paths, op.accepts, only)
	if err != nil {
		return 0, err
	}
	if len(files) == 0 {
		return 0, userError("nofiles")
	}
	if kind == "rename" {
		return a.addRename(files, p)
	}
	if kind == "delete" {
		if _, err := parsePages(p.Pages, 1); err != nil {
			return 0, err
		}
	}
	if kind == "recipe" {
		if p.Recipe == nil {
			return 0, userError("badrequest")
		}
		if err := p.Recipe.check(); err != nil {
			return 0, err
		}
	}
	return a.enqueue(kind, lane, labelOf(files), files, p)
}

// labelOf names a job after the file, the folder or the library it works on.
func labelOf(files []string) string {
	if len(files) == 1 {
		return filepath.Base(files[0])
	}
	dir := filepath.Dir(files[0])
	for _, f := range files {
		for !inside(dir, f) {
			dir = filepath.Dir(dir)
		}
	}
	return filepath.Base(dir)
}

func (a *App) enqueue(kind, lane, label string, items []string, p Params) (int64, error) {
	if lane != "night" {
		lane = "user"
	}
	params, _ := json.Marshal(p)
	counts, _ := json.Marshal(Counts{Total: len(items)})
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// The number of a job is also the batch of its files in the trash, so one
	// that still has files there is never given again.
	r, err := tx.Exec(`INSERT INTO jobs (id, kind, label, params, lane, state, created, counts) VALUES
		(1 + MAX(COALESCE((SELECT MAX(id) FROM jobs), 0), COALESCE((SELECT MAX(batch) FROM trash), 0)), ?, ?, ?, ?, 'queued', ?, ?)`,
		kind, label, string(params), lane, time.Now().Unix(), string(counts))
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	put, err := tx.Prepare(`INSERT INTO job_items (job, n, path) VALUES (?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	for n, f := range items {
		if _, err := put.Exec(id, n, f); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	a.poke()
	return id, nil
}

// poke tells the lanes and the browsers that a job changed.
func (a *App) poke() {
	a.rev.Add(1)
	for _, c := range a.wake {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// work runs the jobs of one lane, one after the other, until ctx ends. A job
// that was running then goes on at the next start with the files still to do.
func (a *App) work(ctx context.Context, lane string) {
	for ctx.Err() == nil {
		j, err := scanJob(a.db.QueryRow(`SELECT `+jobColumns+` FROM jobs
			WHERE lane = ? AND state IN ('running', 'queued', 'finishing') ORDER BY state <> 'queued' DESC, priority DESC, id LIMIT 1`, lane))
		if err == nil {
			err = a.runJob(ctx, j)
		}
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				log.Printf("jobs: %v", err)
			}
			select {
			case <-ctx.Done():
			case <-a.wake[lane]:
			case <-time.After(5 * time.Second): // the command line may have added one
			}
		}
	}
}

type item struct {
	n     int
	path  string
	state string
	bare  bool // done, as settle says; what was done is still to be stored
	Result
}

func (a *App) items(where string, args ...any) ([]item, error) {
	rows, err := a.db.Query(`SELECT n, path, state, result FROM job_items WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []item
	for rows.Next() {
		var i item
		var js string
		if err := rows.Scan(&i.n, &i.path, &i.state, &js); err != nil {
			return nil, err
		}
		i.bare = js == "{}"
		if js != "" {
			if err := json.Unmarshal([]byte(js), &i.Result); err != nil {
				return nil, err
			}
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (a *App) runJob(ctx context.Context, j *Job) error {
	op, ok := operations[j.Kind]
	if !ok {
		_, err := a.db.Exec(`UPDATE jobs SET state = 'cancelled' WHERE id = ?`, j.ID)
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	l := &live{cancel: cancel, current: map[int]current{}, counts: j.Counts, done: make(chan struct{})}
	defer a.rev.Add(1)
	defer a.begin(j.ID, l)()
	items, err := a.items(`job = ? ORDER BY n`, j.ID)
	if err != nil {
		return err
	}
	counts := Counts{Total: len(items)}
	var todo []item
	for _, i := range items {
		counts.add(i.state, i.Result)
		if i.state == "" {
			todo = append(todo, i)
		}
	}
	l.mu.Lock()
	l.counts = counts
	l.mu.Unlock()
	// Only a job nobody paused, cancelled or moved meanwhile may start.
	r, err := a.db.Exec(`UPDATE jobs SET state = 'running', started = CASE started WHEN 0 THEN ? ELSE started END
		WHERE id = ? AND lane = ? AND state IN ('queued', 'running')`, time.Now().Unix(), j.ID, j.Lane)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 && j.State != "finishing" {
		cancel()
	}
	a.rev.Add(1)

	cores := j.Params.Cores
	if cores <= 0 {
		cores = numCPU
		if j.Lane == "night" {
			cores = max(1, numCPU/2)
		}
	}
	jobCores := newGate(int64(cores))
	next := make(chan item)
	var wg sync.WaitGroup
	for range min(op.files, max(1, len(todo))) {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() == nil { // one may be handed out while stopping
					a.runItem(ctx, j, l, op, jobCores, i)
				}
			}
		})
	}
feed:
	for _, i := range todo {
		for j.Lane == "night" && !a.nightTime(time.Now()) {
			l.wait(a, true)
			select {
			case <-ctx.Done():
				break feed
			case <-time.After(3 * time.Second):
			}
		}
		l.wait(a, false)
		// The command line cancels from another process.
		var state string
		if a.db.QueryRow(`SELECT state FROM jobs WHERE id = ?`, j.ID).Scan(&state); state != "running" && state != "finishing" {
			cancel()
		}
		select {
		case <-ctx.Done():
			break feed
		case next <- i:
		}
	}
	close(next)
	wg.Wait()

	// From here on the job can no longer be cancelled: a merge that has begun to
	// put the chapters away must not lose its volumes.
	complete := false
	if ctx.Err() == nil {
		r, err := a.db.Exec(`UPDATE jobs SET state = 'finishing' WHERE id = ? AND state IN ('running', 'finishing')`, j.ID)
		if err != nil {
			return err
		}
		n, _ := r.RowsAffected()
		complete = n > 0
	}
	var state string
	a.db.QueryRow(`SELECT state FROM jobs WHERE id = ?`, j.ID).Scan(&state)
	if complete || state == "cancelled" {
		text := a.end(j, complete && l.counts.Errors == 0)
		l.mu.Lock()
		l.counts.Error = text
		l.mu.Unlock()
	}
	js, _ := json.Marshal(l.counts)
	if complete {
		_, err = a.db.Exec(`UPDATE jobs SET counts = ?, state = 'done', finished = unixepoch() WHERE id = ?`, string(js), j.ID)
	} else { // paused, cancelled or shutting down: the state stands
		_, err = a.db.Exec(`UPDATE jobs SET counts = ? WHERE id = ?`, string(js), j.ID)
	}
	return err
}

func (l *live) wait(a *App, on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.waiting != on {
		l.waiting = on
		a.rev.Add(1)
	}
}

func (a *App) runItem(ctx context.Context, j *Job, l *live, op operation, cores *gate, i item) {
	show := func(done, total int) {
		l.mu.Lock()
		l.current[i.n] = current{i.path, done, total}
		l.mu.Unlock()
		a.rev.Add(1)
	}
	show(0, 0)
	t := &task{App: a, Params: j.Params, ctx: ctx, job: j.ID, n: i.n, cores: cores, progress: show}
	var res Result
	err := safely(func() (err error) {
		res, err = op.run(t, i.path)
		return err
	})
	state := "ok"
	switch {
	case err != nil && ctx.Err() != nil:
		state = "" // do it again next time
	case errors.Is(err, errSkipped):
		state = "skipped"
	case err != nil:
		state, res.Note = "error", codeOf(err)
	}
	if len(res.Problems) > 0 && state != "" {
		state = "error"
	}
	l.mu.Lock()
	delete(l.current, i.n)
	l.counts.add(state, res)
	l.mu.Unlock()
	a.rev.Add(1)
	if state == "" {
		return
	}
	js, _ := json.Marshal(res)
	if _, err := a.db.Exec(`UPDATE job_items SET state = ?, result = ? WHERE job = ? AND n = ?`, state, string(js), j.ID, i.n); err != nil {
		log.Printf("jobs: %v", err)
	}
	if j.Lane == "night" && j.Kind == "validate" && res.Note != "checked" {
		a.countNight(time.Now())
	}
}

// codeOf names an error for the interface.
func codeOf(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "notfound"
	case errors.Is(err, fs.ErrExist):
		return "exists"
	case errors.Is(err, fs.ErrPermission):
		return "permission"
	}
	return errText(err)
}

// nightTime reports whether unattended work may run now: in the night hours,
// and not while the user's own jobs are running.
func (a *App) nightTime(now time.Time) bool {
	if !a.Settings().night(now) {
		return false
	}
	var busy bool
	a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM jobs WHERE lane = 'user' AND state IN ('queued', 'running', 'finishing'))`).Scan(&busy)
	return !busy
}

// control pauses, resumes, cancels, hurries or repeats a job.
func (a *App) control(id int64, action string) error {
	var q string
	switch action {
	case "pause":
		q = `UPDATE jobs SET state = 'paused' WHERE id = ? AND state IN ('queued', 'running')`
	case "resume":
		q = `UPDATE jobs SET state = 'queued' WHERE id = ? AND state = 'paused'`
	case "cancel":
		q = `UPDATE jobs SET state = 'cancelled', finished = unixepoch() WHERE id = ? AND state IN ('queued', 'running', 'paused')`
	case "undo":
		return a.undoRename(id)
	case "first":
		q = `UPDATE jobs SET priority = (SELECT MAX(priority) + 1 FROM jobs) WHERE id = ? AND state = 'queued'`
	case "now": // a night job the user does not want to wait for
		q = `UPDATE jobs SET lane = 'user', state = 'queued' WHERE id = ? AND lane = 'night' AND state IN ('queued', 'running', 'paused')`
	case "retry":
		if _, err := a.db.Exec(`UPDATE job_items SET state = '', result = '' WHERE job = ?
			AND EXISTS (SELECT 1 FROM jobs WHERE id = job AND state IN ('done', 'cancelled') AND (job_items.state = 'error' OR kind = 'merge'))`, id); err != nil {
			return err
		}
		q = `UPDATE jobs SET state = 'queued', finished = 0 WHERE id = ? AND state IN ('done', 'cancelled')`
	case "forget":
		a.mu.Lock()
		busy := a.running[id] != nil
		a.mu.Unlock()
		if busy { // cancelled, but a merge may still be taking its volumes back
			return fs.ErrNotExist
		}
		// A merge whose chapters are in the trash is only hidden: undoing it
		// takes the list of its volumes.
		q = `UPDATE jobs SET state = 'forgotten' WHERE id = ? AND state IN ('done', 'cancelled')`
	default:
		return userError("badrequest")
	}
	r, err := a.db.Exec(q, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fs.ErrNotExist
	}
	if action == "forget" {
		if err := a.tidyJobs(); err != nil {
			return err
		}
	}
	if action == "pause" || action == "cancel" || action == "now" {
		a.mu.Lock()
		l := a.running[id]
		if l != nil {
			l.cancel() // runJob ends it
		}
		a.mu.Unlock()
		if l == nil && action == "cancel" {
			if j, err := a.jobs(`id = ?`, id); err == nil && len(j) > 0 {
				a.end(j[0], false)
			}
		}
	}
	a.poke()
	return nil
}

// controlAll pauses, resumes or cancels every job that is not over, or forgets
// every one that is.
func (a *App) controlAll(action string) error {
	states, ok := map[string]string{"pause": `'queued', 'running'`, "resume": `'paused'`,
		"cancel": `'queued', 'running', 'paused'`, "forget": `'done', 'cancelled'`}[action]
	if !ok {
		return userError("badrequest")
	}
	// The running ones last: stopping them first would start those waiting. The
	// others in the order of the queue, since the first one resumed starts at once.
	jobs, err := a.jobs(`state IN (` + states + `) ORDER BY state = 'running', priority DESC, id`)
	for _, j := range jobs {
		if e := a.control(j.ID, action); !errors.Is(e, fs.ErrNotExist) { // it may have changed meanwhile
			err = errors.Join(err, e)
		}
	}
	return err
}

const keepJobs = 200

func (a *App) tidyJobs() error {
	_, err := a.db.Exec(`DELETE FROM jobs WHERE finished > 0
		AND (state = 'forgotten' OR id NOT IN (SELECT id FROM jobs ORDER BY id DESC LIMIT ?))
		AND NOT (kind = 'merge' AND id IN (SELECT batch FROM trash))`, keepJobs)
	if err == nil {
		_, err = a.db.Exec(`DELETE FROM job_items WHERE job NOT IN (SELECT id FROM jobs)`)
	}
	return err
}

func (a *App) jobs(where string, args ...any) ([]*Job, error) {
	rows, err := a.db.Query(`SELECT `+jobColumns+` FROM jobs WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		l := a.running[j.ID]
		a.mu.Unlock()
		if l != nil {
			l.mu.Lock()
			j.Counts, j.Waiting = l.counts, l.waiting
			for _, n := range sortedKeys(l.current) {
				j.Current = append(j.Current, l.current[n])
			}
			l.mu.Unlock()
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func sortedKeys[V any](m map[int]V) []int {
	var k []int
	for n := range m {
		k = append(k, n)
	}
	slices.Sort(k)
	return k
}

// status is what every open page follows.
func (a *App) status() (any, error) {
	active, err := a.jobs(`state IN ('running', 'finishing', 'queued', 'paused') ORDER BY state IN ('running', 'finishing') DESC, lane DESC, priority DESC, id`)
	if err != nil {
		return nil, err
	}
	recent, err := a.jobs(`state IN ('done', 'cancelled') ORDER BY finished DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	for _, j := range slices.Concat(active, recent) {
		j.Params.Names, j.Params.Merge, j.Params.Cuts, j.Params.Picks = nil, nil, nil, nil // hundreds of files, twice a second
	}
	var bad, trash int
	err = a.db.QueryRow(`SELECT (SELECT COUNT(*) FROM info WHERE problems <> '[]' AND path IN (SELECT path FROM files)),
		(SELECT COUNT(DISTINCT batch) FROM trash WHERE done = 1)`).Scan(&bad, &trash)
	a.mu.Lock()
	defer a.mu.Unlock()
	return map[string]any{"version": version, "changes": a.changes.Load(), "scanning": a.scanning, "bad": bad, "trash": trash, "active": active, "recent": recent}, err
}

// events streams the status whenever it changed, at most twice a second, for as
// long as the session is good: a new password ends it.
func (a *App) events(w http.ResponseWriter, r *http.Request, valid func() bool) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := http.NewResponseController(w)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	last, sent := int64(-1), time.Time{}
	for {
		if now := a.rev.Load() + a.changes.Load(); now != last || time.Since(sent) > 20*time.Second {
			if !valid() {
				return
			}
			last, sent = now, time.Now()
			v, err := a.status()
			if err != nil {
				log.Printf("events: %v", err)
				return
			}
			js, _ := json.Marshal(v)
			if _, err := w.Write(slices.Concat([]byte("data: "), js, []byte("\n\n"))); err != nil || out.Flush() != nil {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}
