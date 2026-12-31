package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// slowOperation adds a kind of job that tells when it starts a file and then
// waits to be released or cancelled.
func slowOperation(t *testing.T) (started chan string, release chan struct{}) {
	t.Helper()
	started, release = make(chan string, 100), make(chan struct{})
	operations["slow"] = operation{run: func(t *task, p string) (Result, error) {
		started <- filepath.Base(p)
		select {
		case <-t.ctx.Done():
			return Result{}, t.ctx.Err()
		case <-release:
			return Result{}, nil
		}
	}, accepts: isCBZ, files: 1}
	t.Cleanup(func() { delete(operations, "slow") })
	return started, release
}

func queueFixture(t *testing.T, files int) (*App, []string) {
	t.Helper()
	root := t.TempDir()
	a := testApp(t, root)
	var out []string
	for i := range files {
		p := filepath.Join(root, "S", fmt.Sprintf("S - %04d.cbz", i+1))
		writeCBZ(t, p, map[string]string{"1.gif": gifPage})
		out = append(out, p)
	}
	return a, out
}

func state(t *testing.T, a *App, id int64) *Job {
	t.Helper()
	j, err := a.jobs(`id = ?`, id)
	if err != nil || len(j) != 1 {
		t.Fatalf("job %d: %v %v", id, j, err)
	}
	return j[0]
}

func TestCancel(t *testing.T) {
	a, files := queueFixture(t, 3)
	started, release := slowOperation(t)
	defer startLanes(t, a)()
	add := func() int64 {
		id, err := a.addJob("slow", "", files, Params{})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	running, waiting := add(), add()
	<-started
	release <- struct{}{}
	<-started
	if err := a.control(waiting, "cancel"); err != nil {
		t.Fatal(err)
	}
	if err := a.control(running, "forget"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a running job must not be forgotten: %v", err)
	}
	if err := a.control(running, "cancel"); err != nil {
		t.Fatal(err)
	}
	for a.isRunning(running) {
		time.Sleep(time.Millisecond)
	}
	if j := state(t, a, running); j.State != "cancelled" || j.Finished == 0 || j.Counts.OK != 1 || j.Counts.Total != 3 {
		t.Errorf("%+v", j)
	}
	if j := state(t, a, waiting); j.State != "cancelled" || j.Counts.OK != 0 {
		t.Errorf("%+v", j)
	}
	// Repeating it does the rest.
	if err := a.control(running, "retry"); err != nil {
		t.Fatal(err)
	}
	if n := <-started; n != "S - 0002.cbz" {
		t.Errorf("started again at %s", n)
	}
	close(release)
	waitJob(t, a, running)
	if c := state(t, a, running).Counts; c.OK != 3 {
		t.Errorf("%+v", c)
	}
}

func TestNightHours(t *testing.T) {
	a, files := queueFixture(t, 1)
	for hours, want := range map[[2]int][]int{{1, 7}: {1, 2, 3, 4, 5, 6}, {22, 2}: {0, 1, 22, 23}, {23, 0}: {23}} {
		a.update(func(s *Settings) { s.NightFrom, s.NightTo = hours[0], hours[1] })
		var got []int
		for h := range 24 {
			if a.nightTime(time.Date(2030, 1, 2, h, 59, 0, 0, time.Local)) {
				got = append(got, h)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%v: %v", hours, got)
		}
	}
	a.update(func(s *Settings) { s.NightFrom, s.NightTo = 5, 5 })
	if !a.nightTime(time.Now()) {
		t.Error("equal hours mean always")
	}
	if _, err := a.addJob("validate", "", files, Params{}); err != nil {
		t.Fatal(err)
	}
	if a.nightTime(time.Now()) {
		t.Error("night work gives way to the user's jobs")
	}
}

func TestNightJobWaits(t *testing.T) {
	a, files := queueFixture(t, 1)
	started, release := slowOperation(t)
	h := time.Now().Hour()
	a.update(func(s *Settings) { s.NightFrom, s.NightTo = (h+3)%24, (h+4)%24 })
	id, err := a.addJob("slow", "night", files, Params{})
	if err != nil {
		t.Fatal(err)
	}
	defer startLanes(t, a, "user", "night")()
	for !state(t, a, id).Waiting {
		time.Sleep(time.Millisecond)
	}
	select {
	case <-started:
		t.Fatal("night work during the day")
	default:
	}
	if err := a.control(id, "now"); err != nil {
		t.Fatal(err)
	}
	<-started
	close(release)
	waitJob(t, a, id)
}

func TestNightWorkCanBeSwitchedOff(t *testing.T) {
	a, files := queueFixture(t, 8)
	mustScan(t, a)
	kinds := func(check, covers bool) (out []string) {
		a.db.Exec(`DELETE FROM jobs; DELETE FROM job_items`)
		a.db.Exec(`DELETE FROM meta WHERE key = 'night'`)
		a.update(func(s *Settings) { s.NightCheck, s.NightCovers, s.NightFrom, s.NightTo = check, covers, 0, 0 })
		if err := a.nightly(time.Now()); err != nil {
			t.Fatal(err)
		}
		list, _ := a.jobs(`1 ORDER BY id`)
		for _, j := range list {
			out = append(out, j.Kind)
		}
		return out
	}
	for _, c := range []struct {
		check, covers bool
		want          []string
	}{{false, false, nil}, {true, false, []string{"validate"}}, {false, true, []string{"covers"}}, {true, true, []string{"covers", "validate"}}} {
		if got := kinds(c.check, c.covers); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %v", c, got)
		}
	}
	a.update(func(s *Settings) { s.PerVolume = len(files) + 1 })
	if got := kinds(false, true); got != nil {
		t.Errorf("too few chapters for a volume: %v", got)
	}
}

func TestOldJobsAreDropped(t *testing.T) {
	a, files := queueFixture(t, 1)
	var first int64
	for i := range keepJobs + 5 {
		id, err := a.enqueue("validate", "", "x", files, Params{})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = id
		}
	}
	a.db.Exec(`UPDATE jobs SET state = 'done', finished = 1 WHERE id <> ?`, first)
	if err := a.tidyJobs(); err != nil {
		t.Fatal(err)
	}
	var jobs, items int
	a.db.QueryRow(`SELECT (SELECT COUNT(*) FROM jobs), (SELECT COUNT(*) FROM job_items)`).Scan(&jobs, &items)
	if jobs != keepJobs+1 || items != jobs || state(t, a, first).State != "queued" {
		t.Errorf("%d jobs, %d files; one still waiting must stay", jobs, items)
	}
}

func TestUnknownJobIsGivenUp(t *testing.T) {
	a, files := queueFixture(t, 1)
	id, _ := a.enqueue("from a later version", "", "x", files, Params{})
	if err := a.runJob(context.Background(), state(t, a, id)); err != nil {
		t.Fatal(err)
	}
	if s := state(t, a, id).State; s != "cancelled" {
		t.Error(s)
	}
}

func TestLabels(t *testing.T) {
	for want, files := range map[string][]string{"a.cbz": {"/l/S/a.cbz"}, "S": {"/l/S/a.cbz", "/l/S/x/b.cbz"}, "l": {"/l/S/a.cbz", "/l/T/a.cbz", "/l/S/b.cbz"}} {
		if got := labelOf(files); got != want {
			t.Errorf("%v: %s", files, got)
		}
	}
}

func TestErrorCodes(t *testing.T) {
	for want, err := range map[string]error{
		"notfound":   &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist},
		"exists":     fs.ErrExist,
		"permission": fmt.Errorf("x: %w", fs.ErrPermission),
		"undone":     userError("undone"),
	} {
		if got := codeOf(err); got != want {
			t.Errorf("%v: %s", err, got)
		}
	}
}

func TestGate(t *testing.T) {
	g := newGate(10)
	big := g.acquire(50) // more than there is, but nothing else is running
	got := make(chan bool)
	go func() { defer g.acquire(5)(); got <- true }()
	select {
	case <-got:
		t.Fatal("there was no room")
	case <-time.After(20 * time.Millisecond):
	}
	big()
	<-got
	half := g.acquire(6)
	go func() { defer g.acquire(6)(); got <- true }()
	select {
	case <-got:
		t.Fatal("there was no room")
	case <-time.After(20 * time.Millisecond):
	}
	g.resize(12) // the user allowed more
	<-got
	half()
	for {
		if used, limit := g.inUse(); used == 0 && limit == 12 {
			break
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCancelAndForgetEverything(t *testing.T) {
	a, files := queueFixture(t, 2)
	started, release := slowOperation(t)
	defer startLanes(t, a)()
	var ids []int64
	for _, lane := range []string{"user", "user", "user", "night"} {
		id, err := a.addJob("slow", lane, files, Params{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	<-started
	if err := a.control(ids[1], "pause"); err != nil {
		t.Fatal(err)
	}
	if err := a.controlAll("forget"); err != nil { // nothing is over yet
		t.Fatal(err)
	}
	if err := a.controlAll("cancel"); err != nil {
		t.Fatal(err)
	}
	for a.isRunning(ids[0]) {
		time.Sleep(time.Millisecond)
	}
	for _, id := range ids {
		if s := state(t, a, id).State; s != "cancelled" {
			t.Errorf("job %d: %s", id, s)
		}
	}
	select {
	case n := <-started:
		t.Errorf("%s was started while everything was being stopped", n)
	default:
	}
	close(release)
	last, err := a.addJob("slow", "", files, Params{})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, a, last)
	waiting, _ := a.enqueue("slow", "night", "x", files, Params{})
	if err := a.controlAll("forget"); err != nil {
		t.Fatal(err)
	}
	if j, _ := a.jobs(`1`); len(j) != 1 || j[0].ID != waiting {
		t.Errorf("only the waiting job must stay: %d", len(j))
	}
	for _, action := range []string{"first", "retry", ""} {
		if err := a.controlAll(action); !errors.Is(err, userError("badrequest")) {
			t.Errorf("%q: %v", action, err)
		}
	}
}

func TestPauseAndResumeAll(t *testing.T) {
	a, files := queueFixture(t, 1)
	started, release := slowOperation(t)
	defer startLanes(t, a)()
	var ids []int64
	for range 3 {
		id, err := a.addJob("slow", "", files, Params{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	<-started
	if err := errors.Join(a.control(ids[2], "first"), a.controlAll("pause")); err != nil {
		t.Fatal(err)
	}
	for a.isRunning(ids[0]) {
		time.Sleep(time.Millisecond)
	}
	for _, id := range ids {
		if s := state(t, a, id).State; s != "paused" {
			t.Errorf("job %d: %s", id, s)
		}
	}
	select {
	case n := <-started:
		t.Errorf("%s was started while everything was being paused", n)
	default:
	}
	if err := a.controlAll("resume"); err != nil {
		t.Fatal(err)
	}
	<-started
	if s := state(t, a, ids[2]).State; s != "running" {
		t.Errorf("the one moved first is %s", s)
	}
	close(release)
	for _, id := range ids {
		waitJob(t, a, id)
	}
}

// A job being stopped still needs what the list knows about it.
func TestForgetWaitsForTheEnd(t *testing.T) {
	a, files := queueFixture(t, 1)
	id, err := a.enqueue("validate", "", "x", files, Params{})
	if err != nil {
		t.Fatal(err)
	}
	a.db.Exec(`UPDATE jobs SET state = 'cancelled', finished = 1`)
	end := a.begin(id, &live{cancel: func() {}, done: make(chan struct{})})
	if err := a.control(id, "forget"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v", err)
	}
	if err := a.controlAll("forget"); err != nil || state(t, a, id).State != "cancelled" {
		t.Errorf("it was forgotten too early: %v", err)
	}
	end()
	if err := a.controlAll("forget"); err != nil {
		t.Error(err)
	}
	if j, _ := a.jobs(`1`); len(j) != 0 {
		t.Errorf("%+v", j)
	}
}

func TestNightsLeft(t *testing.T) {
	a, files := queueFixture(t, 3)
	mustScan(t, a)
	at := func(day, hour int) time.Time { return time.Date(2030, 1, day, hour, 30, 0, 0, time.Local) }
	a.update(func(s *Settings) { s.NightFrom, s.NightTo = 1, 7 })
	see := func(now time.Time, want NightCheck) {
		t.Helper()
		if n, err := a.nightCheck(now, 100); err != nil || n != want {
			t.Errorf("got %+v, want %+v (%v)", n, want, err)
		}
	}
	see(at(2, 3), NightCheck{On: true, From: 1})
	for range 30 {
		a.countNight(at(2, 3))
	}
	see(at(2, 4), NightCheck{On: true, From: 1}) // not over yet
	see(at(2, 9), NightCheck{true, 1, 30, 4})
	for range 10 {
		a.countNight(at(3, 2))
	}
	see(at(3, 6), NightCheck{true, 1, 30, 4})
	see(at(3, 20), NightCheck{true, 1, 10, 5})
	a.db.Exec(`DELETE FROM nights`)

	// Only what was really read at night counts.
	a.update(func(s *Settings) { s.NightFrom, s.NightTo = 0, 0 })
	defer startLanes(t, a, "user", "night")()
	for _, lane := range []string{"user", "night", "night"} {
		id, err := a.addJob("validate", lane, files[:2], Params{Deep: true, Force: lane == "night" && a.checked() == 0})
		if err != nil {
			t.Fatal(err)
		}
		waitJob(t, a, id)
	}
	if n := a.checked(); n != 2 {
		t.Errorf("%d files counted", n)
	}
	n := newClient(t, a).do("GET", "health", nil, "", 200)["night"].(map[string]any)
	if n["on"] != true {
		t.Errorf("%v", n)
	}
}

func (a *App) checked() (n int) {
	a.db.QueryRow(`SELECT ifnull(SUM(checked), 0) FROM nights`).Scan(&n)
	return n
}
