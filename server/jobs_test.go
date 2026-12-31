package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// photo is a noisy page, large enough for WebP to win over PNG.
func photo(seed int) string {
	m := image.NewRGBA(image.Rect(0, 0, 60, 90))
	r := rand.New(rand.NewPCG(1, uint64(seed)))
	for i := range m.Pix {
		m.Pix[i] = uint8(i/200 + r.IntN(12))
		if i%4 == 3 {
			m.Pix[i] = 255
		}
	}
	var b bytes.Buffer
	png.Encode(&b, m)
	return b.String()
}

func names(t *testing.T, p string) []string {
	t.Helper()
	ar, err := openArchive(p)
	if err != nil {
		t.Fatal(err)
	}
	defer ar.Close()
	var out []string
	for _, e := range ar.entries {
		out = append(out, e.name)
	}
	return out
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// startLanes runs the queue until the test ends or stop is called.
func startLanes(t *testing.T, a *App, lanes ...string) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	if lanes == nil {
		lanes = []string{"user"}
	}
	for _, l := range lanes {
		wg.Go(func() { a.work(ctx, l) })
	}
	stop = func() { cancel(); wg.Wait() }
	t.Cleanup(stop)
	return stop
}

func runNow(t *testing.T, a *App, kind string, p Params, paths ...string) []item {
	t.Helper()
	id, err := a.addJob(kind, "", paths, p)
	if err != nil {
		t.Fatal(err)
	}
	return waitJob(t, a, id)
}

func waitJob(t *testing.T, a *App, id int64) []item {
	t.Helper()
	for range 1000 {
		j, err := a.jobs(`id = ?`, id)
		if err != nil {
			t.Fatal(err)
		}
		if j[0].State == "done" {
			items, err := a.items(`job = ? ORDER BY n`, id)
			if err != nil {
				t.Fatal(err)
			}
			return items
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the job never finished")
	return nil
}

func TestOperations(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "Pluto", "Pluto - 0001.cbz")
	book := map[string]string{"ComicInfo.xml": "<ComicInfo/>", "credits.txt": "x", "3.webp": "RIFFnothing"}
	for i, n := range []string{"1.png", "2.png", "4.png", "5.png"} {
		book[n] = photo(i)
	}
	writeCBZ(t, p, book)
	original := read(t, p)
	mustScan(t, a)
	startLanes(t, a)

	if r := runNow(t, a, "validate", Params{}, p); r[0].state != "error" || len(r[0].Problems) != 1 || r[0].Problems[0].Page != 3 || r[0].Problems[0].Error != "notimage" {
		t.Errorf("validate: %+v", r)
	}
	if r := runNow(t, a, "validate", Params{}, p); r[0].Note != "checked" || r[0].state != "error" {
		t.Errorf("an unchanged file is not read again: %+v", r)
	}
	r := runNow(t, a, "webp", Params{KeepInfo: true}, filepath.Join(root, "Pluto"))
	if r[0].state != "ok" || r[0].Changed != 4 || r[0].After >= r[0].Before {
		t.Fatalf("webp: %+v", r)
	}
	want := []string{"page_0001.webp", "page_0002.webp", "page_0003.webp", "page_0004.webp", "page_0005.webp", "ComicInfo.xml"}
	if got := names(t, p); !slices.Equal(got, want) {
		t.Errorf("webp: %v", got)
	}
	var known int
	if a.db.QueryRow(`SELECT COUNT(*) FROM info WHERE path = ? AND problems <> '[]'`, p).Scan(&known); known != 0 {
		t.Error("the old problems must not be reported for the new file")
	}
	if r := runNow(t, a, "webp", Params{}, p); r[0].state != "skipped" || r[0].Note != "already" {
		t.Errorf("webp again: %+v", r)
	}
	if r := runNow(t, a, "comicinfo", Params{}, p); r[0].state != "ok" || len(names(t, p)) != 5 {
		t.Errorf("comicinfo: %+v %v", r, names(t, p))
	}
	if r := runNow(t, a, "delete", Params{Pages: "1, ultime 2", KeepNames: true}, p); r[0].Changed != 3 ||
		!slices.Equal(names(t, p), []string{"page_002.webp", "page_003.webp"}) {
		t.Errorf("delete: %+v %v", r, names(t, p))
	}
	if r := runNow(t, a, "delete", Params{Pages: "1-9"}, p); r[0].state != "error" || r[0].Note != "allpages" {
		t.Errorf("delete everything: %+v", r)
	}

	// Three rewrites, three originals: undoing them all gives the first one.
	g, err := a.trashGroups()
	if err != nil || len(g) != 3 {
		t.Fatalf("trash: %+v %v", g, err)
	}
	if n, err := a.restore(`1`); n != 3 || err != nil {
		t.Errorf("restore: %d %v", n, err)
	}
	if read(t, p) != original {
		t.Error("the original did not come back")
	}
	if _, err := a.purge(`1`); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(root, trashName)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an empty trash leaves its folder behind: %v", err)
	}
	if r := runNow(t, a, "comicinfo", Params{Permanent: true}, p); r[0].state != "ok" {
		t.Errorf("comicinfo: %+v", r)
	}
	if g, _ := a.trashGroups(); len(g) != 0 {
		t.Errorf("deleted for good, yet in the trash: %+v", g)
	}
}

func TestSafeReplacement(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	reset := func() {
		writeCBZ(t, p, map[string]string{"1.gif": gifPage})
		a.db.Exec(`DELETE FROM trash`)
		os.RemoveAll(filepath.Join(root, trashName))
	}
	reset()
	original := read(t, p)

	if err := a.replace(1, "x", p, "stale", []byte("new"), false); !errors.Is(err, errChanged) || read(t, p) != original {
		t.Errorf("a file changed meanwhile must stay: %v", err)
	}

	st, _ := os.Stat(p)
	// The server dies at each point between moving the original and the end.
	for name, crash := range map[string]struct {
		left string // what is found in the original place
		want string
	}{
		"nothing written":  {"", original},
		"half written":     {"ne", original},
		"put back by hand": {"another copy", original},
		"all written":      {"new", "new"},
	} {
		reset()
		hash := "11507a0e2f5e69d5dfa40a62a1bd7b6ee57e6bcd85c67c9b8431b36fff21c437" // of "new"
		if _, _, err := a.stash(1, "x", p, st.Size(), hash); err != nil {
			t.Fatal(err)
		}
		if crash.left != "" {
			os.WriteFile(p, []byte(crash.left), 0o644)
		}
		if err := a.recover(); err != nil {
			t.Fatal(err)
		}
		if got := read(t, p); got != crash.want {
			t.Errorf("%s: found %d bytes", name, len(got))
		}
		if crash.left != "" && crash.left != "new" { // it may be the user's own
			if rows, _ := a.trashRows(`done = 1 AND reason = 'interrupted'`); len(rows) != 1 || read(t, rows[0].stored) != crash.left {
				t.Errorf("%s: what was there is lost: %+v", name, rows)
			}
		}
		var open int
		if a.db.QueryRow(`SELECT COUNT(*) FROM trash WHERE done = 0`).Scan(&open); open != 0 {
			t.Errorf("%s: left unsettled", name)
		}
	}

	reset()
	if _, err := a.db.Exec(`INSERT INTO trash (batch, reason, path, stored, size, time, hash) VALUES (1, '', ?, '/unmounted/x/y/z', 1, 1, 'ab')`, "/unmounted/z"); err != nil {
		t.Fatal(err)
	}
	a.recover()
	a.purge(`1`)
	var rows int
	if a.db.QueryRow(`SELECT COUNT(*) FROM trash`).Scan(&rows); rows != 1 {
		t.Error("a disk that is not mounted must not lose its trash")
	}
}

func TestQueue(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	var files []string
	for _, n := range []string{"1", "2", "3", "4", "5", "6"} {
		p := filepath.Join(root, "S", "S - 000"+n+".cbz")
		writeCBZ(t, p, map[string]string{"1.gif": gifPage})
		files = append(files, p)
	}
	started, release := make(chan string, 10), make(chan struct{})
	operations["test"] = operation{run: func(t *task, p string) (Result, error) {
		started <- filepath.Base(p)
		select {
		case <-t.ctx.Done():
			return Result{}, t.ctx.Err()
		case <-release:
		}
		if strings.Contains(p, "0003") {
			panic("malformed")
		}
		return Result{Before: 10, After: 4}, nil
	}, accepts: isCBZ, files: 1}
	defer delete(operations, "test")

	first, err := a.addJob("test", "", files, Params{})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := a.addJob("test", "", files[:1], Params{})
	third, _ := a.addJob("test", "", files[1:2], Params{})
	stop := startLanes(t, a)
	<-started
	release <- struct{}{}
	<-started // the second file is under way when the server stops
	stop()
	if j, _ := a.jobs(`id = ?`, first); j[0].State != "running" || j[0].Counts.OK != 1 {
		t.Fatalf("after a stop: %+v", j[0])
	}
	startLanes(t, a)
	if n := <-started; n != "S - 0002.cbz" {
		t.Errorf("resumed at %s", n)
	}
	if err := a.control(first, "pause"); err != nil {
		t.Fatal(err)
	}
	if n := <-started; n != "S - 0001.cbz" {
		t.Errorf("while the first is paused the second runs, not %s", n)
	}
	if err := a.control(first, "resume"); err != nil {
		t.Fatal(err)
	}
	if err := a.control(third, "first"); err != nil {
		t.Fatal(err)
	}
	release <- struct{}{}
	if n := <-started; n != "S - 0002.cbz" {
		t.Errorf("third job goes first, not %s", n)
	}
	close(release)
	waitJob(t, a, second)
	waitJob(t, a, first)
	j, _ := a.jobs(`id = ?`, first)
	if c := j[0].Counts; c != (Counts{Total: 6, OK: 5, Errors: 1, Before: 50, After: 20}) {
		t.Errorf("counts: %+v", c)
	}
}

// A new job must not share its number, and so its trash, with a forgotten one.
func TestJobNumbersAreNotReused(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.gif": gifPage + "1", "2.gif": gifPage + "2", "3.gif": gifPage + "3"})
	startLanes(t, a)
	var ids [2]int64
	for i := range ids {
		var err error
		if ids[i], err = a.addJob("delete", "", []string{p}, Params{Pages: "1"}); err != nil {
			t.Fatal(err)
		}
		waitJob(t, a, ids[i])
		if err := a.control(ids[i], "forget"); err != nil {
			t.Fatal(err)
		}
	}
	if ids[0] == ids[1] {
		t.Fatalf("both jobs are number %d", ids[0])
	}
	if n, err := a.restore(`batch = ?`, ids[1]); n != 1 || err != nil {
		t.Errorf("restored %d: %v", n, err)
	}
	if got := names(t, p); len(got) != 2 {
		t.Errorf("only the last change should be undone: %v", got)
	}
}

func TestRunNow(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	a.update(func(s *Settings) { s.NightFrom, s.NightTo = 0, 0 }) // always night
	p := filepath.Join(root, "S", "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.gif": gifPage})
	started, release := make(chan bool, 9), make(chan struct{})
	var busy sync.Mutex
	operations["test"] = operation{run: func(t *task, p string) (Result, error) {
		if !busy.TryLock() {
			started <- false
			return Result{}, nil
		}
		defer busy.Unlock()
		started <- true
		<-release // slow to notice that it has to stop
		return Result{}, t.ctx.Err()
	}, accepts: isCBZ, files: 1}
	defer delete(operations, "test")
	defer startLanes(t, a, "user", "night")()

	id, err := a.addJob("test", "night", []string{p}, Params{})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if err := a.control(id, "now"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
		t.Fatal("both lanes work on the same file")
	case <-time.After(100 * time.Millisecond):
	}
	release <- struct{}{}
	if !<-started {
		t.Fatal("both lanes work on the same file")
	}
	if j, _ := a.jobs(`id = ?`, id); j[0].Lane != "user" || j[0].State != "running" || len(j[0].Current) != 1 {
		t.Errorf("progress is not shown: %+v", j[0])
	}
	release <- struct{}{}
	if r := waitJob(t, a, id); r[0].state != "ok" {
		t.Errorf("%+v", r)
	}
	if a.control(id, "now") == nil || a.control(id, "dance") == nil || a.control(999, "pause") == nil {
		t.Error("controls that do not apply must be refused")
	}
}

// The server dies after changing a file and before noting that in the job.
func TestInterruptedJobChangesAFileOnce(t *testing.T) {
	for name, crash := range map[string]struct {
		permanent, settled bool
	}{"before settling": {false, false}, "after settling": {false, true}, "deleted for good": {true, true}} {
		root := t.TempDir()
		a := testApp(t, root)
		p := filepath.Join(root, "S", "S - 0001.cbz")
		writeCBZ(t, p, map[string]string{"1.gif": gifPage + "1", "2.gif": gifPage + "2", "3.gif": gifPage + "3"})
		id, err := a.addJob("delete", "", []string{p}, Params{Pages: "1", Permanent: crash.permanent})
		if err != nil {
			t.Fatal(err)
		}
		a.db.Exec(`UPDATE jobs SET state = 'running' WHERE id = ?`, id)
		task := &task{App: a, Params: Params{Pages: "1", Permanent: crash.permanent}, ctx: t.Context(), job: id, cores: newGate(1), progress: func(int, int) {}}
		if _, err := deletePages(task, p); err != nil {
			t.Fatal(err)
		}
		if !crash.settled { // undo the last step
			a.db.Exec(`UPDATE trash SET done = 0`)
			a.db.Exec(`UPDATE job_items SET state = ''`)
		}
		if err := a.recover(); err != nil {
			t.Fatal(err)
		}
		startLanes(t, a)
		if r := waitJob(t, a, id); r[0].state != "ok" {
			t.Errorf("%s: %+v", name, r)
		}
		if got := names(t, p); len(got) != 2 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestExpand(t *testing.T) {
	a, root := testLibrary(t)
	akira := filepath.Join(root, "Akira")
	v1, ch, sp := filepath.Join(akira, "Akira V001.cbz"), filepath.Join(akira, "Akira - 0010.cbz"), filepath.Join(akira, "Specials", "Akira - SP01.cbz")
	check := func(when string, want []string, paths ...string) {
		t.Helper()
		got, err := a.expand(paths, isCBZ, "1")
		slices.Sort(got)
		slices.Sort(want)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v %v", when, got, err)
		}
	}
	check("not scanned yet", []string{v1, ch, sp}, akira)
	mustScan(t, a)
	check("a folder", []string{v1, ch, sp}, akira)
	check("a file twice, and its folder", []string{v1, ch, sp}, v1, akira, v1+"/.", akira+"/")
	check("a library", []string{v1, ch, sp, filepath.Join(root, "Pluto", "Pluto - 0001.cbz")}, root)
	for _, p := range []string{filepath.Join(akira, "none.cbz"), "/etc/passwd", filepath.Join(root, ".Trash-1000"), "Akira"} {
		if got, err := a.expand([]string{p}, isCBZ, "1"); err == nil {
			t.Errorf("%s gave %v", p, got)
		}
	}
	if _, err := a.addJob("validate", "", []string{filepath.Join(root, "2026_errors.txt")}, Params{}); err == nil {
		t.Error("a job without archives must be refused")
	}
	for _, kind := range []string{"merge", "covers", "copies", "nothing"} {
		if _, err := a.addJob(kind, "", []string{akira}, Params{}); err == nil {
			t.Errorf("%s cannot be asked for this way", kind)
		}
	}
	if _, err := a.addJob("delete", "", []string{akira}, Params{Pages: "x"}); err == nil {
		t.Error("a page list that makes no sense must be refused at once")
	}
}

// The interface reads page lists by the same rules: web/test/pages.test.js
// uses this table too.
func TestParsePages(t *testing.T) {
	var table map[string][]int
	if err := json.Unmarshal([]byte(read(t, "testdata/pages.json")), &table); err != nil {
		t.Fatal(err)
	}
	for text, want := range table {
		m, err := parsePages(text, 10)
		if got := sortedKeys(m); (err != nil) != (want == nil) || !slices.Equal(got, want) {
			t.Errorf("%q: %v %v", text, got, err)
		}
	}
	for _, text := range []string{"", ",", " \n"} {
		if _, err := parsePages(text, 10); err == nil {
			t.Errorf("%q must be refused", text)
		}
	}
}

// Looking at a file while it is being validated finds out about its jacket.
func TestValidateKeepsWhatIsKnown(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.png": pngPage(t, 90, 60, color.RGBA{200, 30, 30, 255})})
	looked := false
	run := &task{App: a, Params: Params{Deep: true}, ctx: t.Context(), cores: newGate(1), progress: func(int, int) {
		if !looked {
			looked = true
			if _, err := a.Thumb(p, coverPage); err != nil {
				t.Error(err)
			}
		}
	}}
	if _, err := validate(run, p); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	if i, err := a.info(p, st); err != nil || i.Wide != 1 || i.Depth != "deep" {
		t.Errorf("%+v %v", i, err)
	}
}

func TestCheckImage(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 32, 32)), nil)
	at := bytes.Index(b.Bytes(), []byte("\xff\xc0")) // start of frame
	patch := func(offset int, v byte) []byte {
		c := bytes.Clone(b.Bytes())
		c[at+offset] = v
		return c
	}
	good := photo(1)
	for name, c := range map[string]struct {
		data        []byte
		quick, deep string
	}{
		"good":                {[]byte(good), "", ""},
		"12 bits":             {patch(4, 12), "", ""},
		"arithmetic coding":   {patch(1, 0xc9), "", ""},
		"cut":                 {[]byte(good[:len(good)/2]), "", "png: invalid format: not enough pixel data"},
		"not an image":        {[]byte("hello"), "notimage", "notimage"},
		"empty":               {nil, "notimage", "notimage"},
		"a page of a website": {[]byte("\n <!DOCTYPE html><p>404"), "webpage", "webpage"},
	} {
		for deep, want := range map[bool]string{false: c.quick, true: c.deep} {
			got := ""
			if err := checkImage(c.data, deep); err != nil {
				got = errText(err)
			}
			if got != want {
				t.Errorf("%s, deep %v: %q instead of %q", name, deep, got, want)
			}
		}
	}
	if _, err := (Change{Percent: 50}).apply(patch(4, 12), 75); !errors.Is(err, userError("unsupported")) {
		t.Errorf("editing one: %v", err)
	}
}

// turned is a JPEG whose left half is red and right half blue, 32 by 16, with
// an EXIF tag that asks to turn it.
func turned(tag byte) []byte {
	m := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for i := range 32 * 16 {
		c := color.RGBA{255, 0, 0, 255}
		if i%32 >= 16 {
			c = color.RGBA{0, 0, 255, 255}
		}
		if i/32 >= 8 { // darker below
			c.R, c.B = c.R/2, c.B/2
		}
		m.Set(i%32, i/32, c)
	}
	var b bytes.Buffer
	jpeg.Encode(&b, m, &jpeg.Options{Quality: 100})
	exif := "\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(tag) + "\x00\x00\x00\x00\x00\x00"
	return append([]byte("\xff\xd8"+exif), b.Bytes()[2:]...)
}

func TestUpright(t *testing.T) {
	// The colour of each corner, clockwise from the top left: r and b, or R and
	// B from the darker half.
	for tag, want := range []string{0: "rbBR", 1: "rbBR", 2: "brRB", 3: "BRrb", 4: "RBbr", 5: "rRBb", 6: "RrbB", 7: "BbrR", 8: "bBRr", 9: "rbBR"} {
		page := turned(byte(tag))
		if got := orientation(page); got != tag {
			t.Errorf("orientation %d read as %d", tag, got)
		}
		webp, err := encodeWebP(page, 90)
		if err != nil {
			t.Fatal(err)
		}
		half, err := Change{Percent: 100}.apply(page, 90)
		if err != nil {
			t.Fatal(err)
		}
		for from, b := range map[string][]byte{"jpeg": page, "webp": webp, "edited": half[0]} {
			m, _, err := decode(b)
			if err != nil {
				t.Fatal(err)
			}
			w, h := m.Bounds().Dx(), m.Bounds().Dy()
			if (w < h) != (tag >= 5 && tag <= 8) {
				t.Errorf("%d, %s: %dx%d", tag, from, w, h)
			}
			got := ""
			for _, p := range []image.Point{{3, 3}, {w - 4, 3}, {w - 4, h - 4}, {3, h - 4}} {
				r, _, b, _ := m.At(p.X, p.Y).RGBA()
				c := "r"
				if b > r {
					c = "b"
				}
				if max(r, b) < 0xb000 {
					c = strings.ToUpper(c)
				}
				got += c
			}
			if got != want {
				t.Errorf("%d, %s: corners %s instead of %s", tag, from, got, want)
			}
		}
	}
	if orientation([]byte("no EXIF here")) != 1 || orientation([]byte("Exif\x00\x00MM\x00\x2a\xff\xff\xff\xff")) != 1 {
		t.Error("without a tag nothing is turned")
	}
	a := testApp(t, t.TempDir())
	if p, err := a.storePicture("x", turned(6)); err != nil || p.Width != 16 || p.Height != 32 {
		t.Errorf("the size shown is not that of the turned picture: %+v %v", p, err)
	}
}

// writeRAR makes a RAR 4 archive with stored files, since no free tool can.
func writeRAR(t *testing.T, p string, files [][2]string) { writeRARWith(t, p, files, false) }

func writeRARWith(t *testing.T, p string, files [][2]string, solid bool) {
	t.Helper()
	b := []byte("Rar!\x1a\x07\x00")
	block := func(kind byte, flags uint16, body, data []byte) {
		h := binary.LittleEndian.AppendUint16([]byte{kind}, flags)
		h = binary.LittleEndian.AppendUint16(h, uint16(7+len(body)))
		h = append(h, body...)
		b = binary.LittleEndian.AppendUint16(b, uint16(crc32.ChecksumIEEE(h)))
		b = append(append(b, h...), data...)
	}
	var archive, file uint16
	if solid {
		archive, file = 8, 0x10
	}
	block(0x73, archive, make([]byte, 6), nil)
	for _, f := range files {
		le := binary.LittleEndian
		h := le.AppendUint32(nil, uint32(len(f[1])))
		h = le.AppendUint32(h, uint32(len(f[1])))
		h = append(h, 3)
		h = le.AppendUint32(h, crc32.ChecksumIEEE([]byte(f[1])))
		h = le.AppendUint32(h, 0x58210000)
		h = append(h, 20, 0x30)
		h = le.AppendUint16(h, uint16(len(f[0])))
		h = le.AppendUint32(h, 0o100644)
		block(0x74, 0x8000|file, append(h, f[0]...), []byte(f[1]))
	}
	block(0x7b, 0x4000, nil, nil)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCBR(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	p := filepath.Join(root, "S", "S - 0001.cbr")
	writeRAR(t, p, [][2]string{{"b.png", photo(2)}, {"readme.txt", "x"}, {"a.png", photo(1)}})
	startLanes(t, a)
	if jpg, err := a.Thumb(p, coverPage); err != nil || len(jpg) == 0 {
		t.Errorf("thumbnail: %v", err)
	}
	if r := runNow(t, a, "cbr", Params{TrashSource: true}, p); r[0].state != "ok" || r[0].Pages != 2 {
		t.Fatalf("%+v", r)
	}
	target := filepath.Join(root, "S", "S - 0001.cbz")
	if got := names(t, target); !slices.Equal(got, []string{"page_001.png", "page_002.png"}) {
		t.Errorf("%v", got)
	}
	if b, _ := a.pageBytes(target, 0); string(b) != photo(1) {
		t.Error("the pages are in the wrong order")
	}
	if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the source should be in the trash")
	}
	if n, err := a.restore(`1`); n != 1 || err != nil {
		t.Errorf("restore: %d %v", n, err)
	}
	if r := runNow(t, a, "cbr", Params{}, p); r[0].Note != "exists" || r[0].state != "skipped" {
		t.Errorf("an existing target is kept: %+v", r)
	}
}

func TestColourOf(t *testing.T) {
	// A page of the first colour, with a share of the second at the top.
	page := func(c, top color.RGBA, percent int) *image.RGBA {
		m := image.NewRGBA(image.Rect(0, 0, 90, 300))
		draw.Draw(m, m.Rect, image.NewUniform(c), image.Point{}, draw.Src)
		draw.Draw(m, image.Rect(0, 0, 90, 3*percent), image.NewUniform(top), image.Point{}, draw.Src)
		return m
	}
	white, black, red, pale := color.RGBA{250, 250, 250, 255}, color.RGBA{0, 0, 0, 255}, color.RGBA{200, 40, 30, 255}, color.RGBA{120, 100, 90, 255}
	for i, c := range []struct {
		m    *image.RGBA
		want int
	}{
		{page(red, black, 0), 2}, {page(white, black, 40), 0}, {page(red, white, 10), 2},
		{page(red, white, 30), 1},  // on white paper
		{page(black, pale, 10), 1}, // a dark cover with a grey robot
		{page(white, red, 2), 0},   // a stamp
		{image.NewRGBA(image.Rect(0, 0, 0, 0)), 0},
	} {
		if got := colourOf(c.m); got != c.want {
			t.Errorf("%d: %d, want %d", i, got, c.want)
		}
	}
}

func TestWebPKeepsColours(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 80, 16))
	want := []color.RGBA{{255, 255, 255, 255}, {0, 0, 0, 255}, {220, 30, 40, 255}, {20, 160, 60, 255}, {30, 60, 200, 255}}
	for x := range 80 {
		for y := range 16 {
			m.Set(x, y, want[x/16])
		}
	}
	var b bytes.Buffer
	png.Encode(&b, m)
	w, err := encodeWebP(b.Bytes(), 95)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := decode(w)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range want {
		r, g, b, _ := got.At(i*16+8, 8).RGBA()
		for _, d := range []int{int(r>>8) - int(c.R), int(g>>8) - int(c.G), int(b>>8) - int(c.B)} {
			if d < -8 || d > 8 {
				t.Errorf("%v became %d %d %d", c, r>>8, g>>8, b>>8)
				break
			}
		}
	}
}
