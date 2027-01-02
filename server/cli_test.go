package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func command(data string, args ...string) (int, string) {
	var out bytes.Buffer
	code := runCommand(args, data, &out, &out)
	return code, out.String()
}

func listing(t *testing.T, dir string) (out []string) {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		if !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out
}

func series(t *testing.T, dir string, chapters int) {
	for n := 1; n <= chapters; n++ {
		writeCBZ(t, filepath.Join(dir, fmt.Sprintf("S - %04d.cbz", n)), map[string]string{"b.png": photo(n), "a.png": photo(n + 100), "ComicInfo.xml": "<ComicInfo/>", "x.txt": "x"})
	}
}

func TestCommandLine(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(t.TempDir(), "S")
	series(t, dir, 5)
	os.WriteFile(filepath.Join(dir, "broken.cbz"), []byte("no"), 0o644)
	for _, c := range []struct {
		code int
		want string
		args string
	}{
		{2, "unknown command 'frob'", "frob"},
		{2, "missing directory for 'merge'", "merge --force"},
		{2, "unknown option '--x'", "merge --x DIR"},
		{2, "unexpected argument 'b'", "merge DIR b"},
		{2, "option not valid for 'validate'", "validate --force DIR"},
		{2, "--threads expects", "validate DIR --threads -1"},
		{2, "--chapters expects", "merge DIR --chapters 1,x"},
		{2, "expects a value", "merge DIR --chapters"},
		{1, "mutually exclusive", "merge DIR --chapters 1 --chapters-per-volume 2"},
		{1, "not a valid directory", "merge /no/such/folder"},
		{0, "No .cbr files found", "cbr-to-cbz DIR"},
		{0, "S: Not enough chapters for a full volume (5 chapter(s), 7.0 per volume)", "merge DIR"},
		{1, "FAIL broken.cbz: not a complete ZIP or RAR file\nValid: 5  Invalid: 1  Total: 6", "validate --threads 2 DIR"},
		{0, "S - 0001.cbz: 2 page(s) converted", "convert-webp DIR"},
		{0, "Converted: 0  Skipped: 6", "convert-webp DIR"},
		{0, "S: 2 volume(s) created", "merge DIR --chapters 2,3"},
	} {
		code, out := command(data, strings.Fields(strings.ReplaceAll(c.args, "DIR", dir))...)
		if code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%s: %d\n%s", c.args, code, out)
		}
	}
	if got := listing(t, dir); !slices.Equal(got, []string{"S V001.cbz", "S V002.cbz", "broken.cbz"}) {
		t.Errorf("%v", got)
	}
	// What a command moved away can be brought back from the browser.
	a, err := openApp(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	if n, err := a.undoMerge("4"); n != 5 || err != nil {
		t.Errorf("restored %d: %v", n, err)
	}
}

// With a server on the same data folder the command only queues the work.
func TestCommandLineBesideServer(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(t.TempDir(), "S")
	series(t, dir, 7)
	a, err := openApp(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	if own, err := a.claim(); !own || err != nil {
		t.Fatal(own, err)
	}
	done := make(chan string, 1)
	go func() { _, out := command(data, "merge", dir); done <- out }()
	select {
	case out := <-done:
		t.Fatalf("it did the work itself: %s", out)
	case <-time.After(300 * time.Millisecond):
	}
	startLanes(t, a)
	select {
	case out := <-done:
		if !strings.Contains(out, "S: 1 volume(s) created") {
			t.Error(out)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the server did not take the job")
	}
}

func TestNight(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	series(t, filepath.Join(root, "S"), 8)
	writeCBZ(t, filepath.Join(root, "S", "Extra", "S - 0009.cbz"), map[string]string{"1.png": photo(1)})
	mustScan(t, a)
	at := func(h int) time.Time { return time.Date(2030, 1, 2, h, 0, 0, 0, time.Local) }
	count := func() (n int) { a.db.QueryRow(`SELECT COUNT(*) FROM jobs`).Scan(&n); return n }
	a.nightly(at(12))
	if count() != 0 {
		t.Fatal("work during the day")
	}
	a.nightly(at(2))
	a.nightly(at(3))
	jobs, _ := a.jobs(`lane = 'night' ORDER BY id`)
	if len(jobs) != 2 || jobs[0].Kind != "covers" || jobs[0].Counts.Total != 1 || jobs[1].Kind != "validate" || jobs[1].Counts.Total != 9 {
		t.Fatalf("%+v", jobs)
	}
	a.update(func(s *Settings) { s.NightFrom, s.NightTo = 0, 0 }) // always night
	before := read(t, filepath.Join(root, "S", "S - 0001.cbz"))
	stop := startLanes(t, a, "night")
	waitJob(t, a, jobs[0].ID)
	for _, i := range waitJob(t, a, jobs[1].ID) {
		if i.state != "ok" {
			t.Errorf("%+v", i)
		}
	}
	stop()
	if read(t, filepath.Join(root, "S", "S - 0001.cbz")) != before {
		t.Error("night work changed a file")
	}
	a.db.Exec(`UPDATE suggested SET sizes = '[4,4]'`)
	h, err := a.health()
	if err != nil {
		t.Fatal(err)
	}
	if m := h.(map[string]any)["issues"].(map[string]issues)["merge"]; m.Count != 1 || m.Rows[0].Volumes != 2 {
		t.Errorf("%+v", m)
	}
	a.nightly(at(2).AddDate(0, 0, 1))
	if count() != 2 {
		t.Error("everything is known already")
	}
}

// TestSameAsLazarus runs the desktop program and this one on equal folders:
//
//	CBZMANAGER_LAZARUS=/usr/bin/cbzmanager go test -run Lazarus
func TestSameAsLazarus(t *testing.T) {
	bin := os.Getenv("CBZMANAGER_LAZARUS")
	if bin == "" {
		t.Skip("CBZMANAGER_LAZARUS is not set")
	}
	for _, args := range []string{
		"validate", "convert-webp", "convert-webp --delete", "merge", "merge --force", "merge --delete", "merge --chapters 3,2",
		"merge --chapters 3,20", "merge --chapters-per-volume 4", "merge --chapters-per-volume 4 --force", "merge --chapters-per-volume 30 --force",
		"cbr-to-cbz", "cbr-to-cbz --delete", "validate --force", "merge --bad", "merge --chapters 0",
	} {
		for _, volumes := range []int{0, 2} {
			t.Run(fmt.Sprint(args, " ", volumes), func(t *testing.T) {
				t.Parallel()
				var dirs [2]string
				for i := range dirs {
					dirs[i] = filepath.Join(t.TempDir(), "S")
					first := 1
					if volumes > 0 {
						first = 10 // 9 chapters in 2 volumes: 4.5 each
						for v := range volumes {
							writeCBZ(t, filepath.Join(dirs[i], fmt.Sprintf("S V%03d.cbz", v+1)), map[string]string{"1.png": photo(v)})
						}
					}
					for n := first; n < first+17; n++ {
						writeCBZ(t, filepath.Join(dirs[i], fmt.Sprintf("S - %04d.cbz", n)),
							map[string]string{"b.png": photo(n), "a.png": photo(n + 100), "ComicInfo.xml": "<ComicInfo/>", "x.txt": "x"})
					}
					writeCBZ(t, filepath.Join(dirs[i], "S - 0012_5.cbz"), map[string]string{"1.png": photo(500)})
					writeCBZ(t, filepath.Join(dirs[i], "S - SP01.cbz"), map[string]string{"1.png": photo(501)})
					writeCBZ(t, filepath.Join(dirs[i], "Other - 0001.cbz"), map[string]string{"1.png": photo(502)})
					writeRAR(t, filepath.Join(dirs[i], "R - 0001.cbr"), [][2]string{{"1.png", photo(1)}, {"2.png", photo(2)}, {"x.txt", "x"}})
				}
				words := strings.Fields(args)
				run := exec.Command(bin, append([]string{words[0], dirs[0]}, words[1:]...)...)
				out, _ := run.CombinedOutput()
				code, mine := command(t.TempDir(), append([]string{words[0], dirs[1]}, words[1:]...)...)
				if got := run.ProcessState.ExitCode(); got != code {
					t.Errorf("exit code %d, here %d\n%s\n---\n%s", got, code, out, mine)
				}
				theirs := slices.DeleteFunc(listing(t, dirs[0]), func(n string) bool { return strings.Contains(n, "_OLD") })
				if got := listing(t, dirs[1]); !slices.Equal(got, theirs) {
					t.Fatalf("files\n%v\nhere\n%v\n%s\n---\n%s", theirs, got, out, mine)
				}
				for _, n := range theirs {
					if isCBR(n) {
						continue
					}
					x, y := pagesOf(t, filepath.Join(dirs[0], n)), pagesOf(t, filepath.Join(dirs[1], n))
					if len(x) != len(y) {
						t.Errorf("%s: %d entries, here %d", n, len(x), len(y))
						continue
					}
					for i := range x {
						// The WebP encoder may differ, everything else may not.
						if x[i].name != y[i].name || ext(x[i].name) != ".webp" && !bytes.Equal(x[i].data, y[i].data) {
							t.Errorf("%s: %s differs from %s", n, x[i].name, y[i].name)
						}
					}
				}
			})
		}
	}
}

func pagesOf(t *testing.T, p string) []entry {
	t.Helper()
	ar, err := openArchive(p)
	if err != nil {
		t.Fatal(err)
	}
	defer ar.Close()
	out := ar.pages()
	for i := range out {
		if out[i].data, err = out[i].bytes(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestMessages(t *testing.T) {
	for code, want := range map[string]string{
		"noimages":              "no images inside",
		"S - 1.cbz: noimages":   "S - 1.cbz: no images inside",
		"a: b: checksum":        "a: b: wrong checksum",
		"disk on fire":          "disk on fire",
		"x.cbz: disk on fire":   "x.cbz: disk on fire",
		"noimages: not a code.": "noimages: not a code.",
		"":                      "",
	} {
		if got := message(code); got != want {
			t.Errorf("%q: %q", code, got)
		}
	}
}

func TestCommandLineOptions(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(t.TempDir(), "S")
	run := func(code int, want, args string) {
		t.Helper()
		got, out := command(data, strings.Fields(strings.ReplaceAll(args, "DIR", dir))...)
		if got != code || !strings.Contains(out, want) {
			t.Errorf("%s: %d\n%s", args, got, out)
		}
	}
	trash := func() (files int) {
		t.Helper()
		a, err := openApp(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer a.close()
		a.db.QueryRow(`SELECT COUNT(*) FROM trash`).Scan(&files)
		return files
	}
	os.Mkdir(dir, 0o755)
	run(0, "No .cbz files found", "validate DIR")
	run(0, "No .cbz files found", "convert-webp DIR")
	run(0, "No chapter files found", "merge DIR")

	cbr := filepath.Join(dir, "S - 0001.cbr")
	writeRAR(t, cbr, [][2]string{{"1.png", photo(1)}, {"2.png", photo(2)}})
	run(0, "S - 0001.cbr: 2 page(s) -> .cbz\nSummary: Converted: 1  Skipped: 0", "cbr-to-cbz DIR")
	run(0, "S - 0001.cbr: a file with this name already exists", "cbr-to-cbz DIR")
	if got := listing(t, dir); !slices.Equal(got, []string{"S - 0001.cbr", "S - 0001.cbz"}) {
		t.Errorf("%v", got)
	}
	os.Remove(filepath.Join(dir, "S - 0001.cbz"))
	run(0, "Converted: 1", "cbr-to-cbz DIR --delete")
	if got := listing(t, dir); !slices.Equal(got, []string{"S - 0001.cbz"}) || trash() != 0 {
		t.Errorf("--delete: %v, %d in the trash", got, trash())
	}

	series(t, dir, 5)
	run(0, "Converted: 5", "convert-webp --delete DIR")
	if trash() != 0 {
		t.Error("--delete must not fill the trash")
	}
	os.WriteFile(filepath.Join(dir, "S - 0002.cbz"), []byte("broken"), 0o644)
	run(1, "S: S V001.cbz: S - 0002.cbz: not a complete ZIP or RAR file; nothing was merged", "merge DIR --chapters-per-volume 2")
	run(1, "Valid: 4  Invalid: 1  Total: 5", "validate DIR")
	if got := listing(t, dir); len(got) != 5 {
		t.Errorf("a failed merge changed something: %v", got)
	}
	series(t, dir, 5)
	writeCBZ(t, filepath.Join(dir, "Other - 0001.cbz"), map[string]string{"1.png": photo(1)})
	run(0, "Other: Not enough chapters", "merge DIR --chapters-per-volume 2")
	run(0, "Other: 1 volume(s) created\nS: 1 volume(s) created", "merge DIR --force --delete")
	if got := listing(t, dir); !slices.Equal(got, []string{"Other V001.cbz", "S V001.cbz", "S V002.cbz", "S V003.cbz"}) || trash() != 4 {
		t.Errorf("%v, %d in the trash", got, trash())
	}
}

// Ctrl+C finishes the file in progress and leaves the others alone.
func TestCommandLineInterrupted(t *testing.T) {
	a, files := queueFixture(t, 3)
	started, release := slowOperation(t)
	ctx, cancel := context.WithCancel(t.Context())
	c := &console{a, true, ctx, io.Discard, io.Discard}
	ended := make(chan error, 1)
	seen := 0
	go func() {
		_, err := c.job("slow", "x", files, Params{}, func(string, item) { seen++ })
		ended <- err
	}()
	<-started
	release <- struct{}{}
	<-started
	cancel()
	if err := <-ended; err == nil || err.Error() != "interrupted" {
		t.Errorf("%v", err)
	}
	if j, _ := a.jobs(`1`); seen != 1 || j[0].State != "cancelled" || j[0].Counts.OK != 1 {
		t.Errorf("%d shown, %+v", seen, j[0])
	}
}

// The server that was doing the work goes away: the command goes on by itself.
func TestCommandLineOutlivesTheServer(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(t.TempDir(), "S")
	series(t, dir, 2)
	a, err := openApp(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if own, err := a.claim(); !own || err != nil {
		t.Fatal(own, err)
	}
	done := make(chan string, 1)
	go func() { _, out := command(data, "validate", dir); done <- out }()
	for { // until the job is queued
		if j, _ := a.jobs(`1`); len(j) == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	a.close()
	select {
	case out := <-done:
		if !strings.Contains(out, "Valid: 2  Invalid: 0") {
			t.Error(out)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("it waits for ever")
	}
}

// A file counts as done as soon as it is written; what was done to it follows.
func TestCommandWaitsForTheResult(t *testing.T) {
	real := operations["webp"]
	defer func() { operations["webp"] = real }()
	operations["webp"] = operation{files: 1, run: func(t *task, p string) (Result, error) {
		t.db.Exec(`UPDATE job_items SET state = 'ok', result = '{}' WHERE job = ? AND path = ?`, t.job, p) // as settle does
		time.Sleep(300 * time.Millisecond)
		return Result{Pages: 2, Changed: 2}, nil
	}}
	dir := filepath.Join(t.TempDir(), "S")
	series(t, dir, 1)
	if code, out := command(t.TempDir(), "convert-webp", dir); code != 0 || !strings.Contains(out, "S - 0001.cbz: 2 page(s) converted") {
		t.Errorf("%d\n%s", code, out)
	}
}
