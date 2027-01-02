package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestClassify(t *testing.T) {
	for name, want := range map[string]struct {
		kind Kind
		n    int
	}{
		"Akira V001.cbz":                            {Volume, 1},
		"Spider-Man - 001.cbz":                      {Chapter, 1},
		"Series - 010_15.cbz":                       {Chapter, 10},
		"Tropic of the Sea - 0000_0029_2023.cbz":    {Chapter, 0},
		"Dylan Dog Old Boy - 0027.CBR":              {Chapter, 27},
		"Series - SP01.cbz":                         {Special, 0},
		"Series - 001_OLD.cbz":                      {Backup, 0},
		"Series V001_OLD.cbz":                       {Backup, 0},
		"Series - 010.5.cbz":                        {Other, 0},
		"Series - .cbz":                             {Other, 0},
		"Tex 016 - Il fuoco!.cbz":                   {Other, 0},
		"Dylan Dog - 0281 Il camino della vita.cbz": {Other, 0},
	} {
		if k, n := classify(name); k != want.kind || n != want.n {
			t.Errorf("%s: got %s %d, want %s %d", name, k, n, want.kind, want.n)
		}
	}
}

func TestTitledFiles(t *testing.T) {
	names := []string{
		"Tex 003 - Fuorilegge.cbz", "Tex 016 - Il fuoco!.cbz", "Tex 110 - 1880.cbz",
		"Dylan Dog - 0251 - Il guardiano.cbz", "Dylan Dog - 0254 Vite in gioco.cbz", "Dylan Dog - 0255.cbz", "Dylan Dog - 0256_ Poi.cbz",
		"Mob Psycho 100 - SP01.cbz", "Mob Psycho 100 - Extra.cbz", "Mob Psycho 100 - 0001.cbz",
		"Kaguya 2 - 0001.cbz", "Kaguya 2 - 0002.cbz", "Kaguya 2 - Extra.cbz", "Kaguya 3 - 0001.cbz", "Kaguya 3 - 0002.cbz",
		"1 Second - Prologue.cbz", "Akira 1 - Neo V001.cbz", "Akira 2 - Neo V002.cbz", "Alone 7 - Once.cbz",
	}
	want := map[string]numberTitle{
		names[0]: {"003", "Fuorilegge"}, names[1]: {"016", "Il fuoco!"}, names[2]: {"110", "1880"},
		names[3]: {"0251", "Il guardiano"}, names[4]: {"0254", "Vite in gioco"}, names[6]: {"0256", "Poi"},
	}
	if got := titledFiles(names); !maps.Equal(got, want) {
		t.Errorf("got %v", got)
	}

	a, dir := testApp(t, t.TempDir()), t.TempDir()
	for _, n := range names[:8] {
		writeCBZ(t, filepath.Join(dir, n), map[string]string{"1.gif": gifPage})
	}
	files, _, err := a.readFolder(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Name] = fmt.Sprint(f.Kind, " ", f.Number)
	}
	for n, w := range map[string]string{names[0]: "titled 3", names[1]: "titled 16", names[2]: "chapter 1880", names[5]: "chapter 255", names[7]: "special 0"} {
		if got[n] != w {
			t.Errorf("%s: %s, want %s", n, got[n], w)
		}
	}
}

func writeCBZ(t *testing.T, p string, entries map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for name, body := range entries {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

const gifPage = "GIF89a\x01\x00\x01\x00\x80\x00\x00\xff\xff\xff\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"

func testLibrary(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	page := map[string]string{"notes.txt": "x", "page_002.gif": gifPage + "2", "page_001.gif": gifPage + "1"}
	writeCBZ(t, filepath.Join(root, "Akira", "Akira V001.cbz"), page)
	writeCBZ(t, filepath.Join(root, "Akira", "Akira - 0010.cbz"), page)
	writeCBZ(t, filepath.Join(root, "Akira", "Specials", "Akira - SP01.cbz"), page)
	writeCBZ(t, filepath.Join(root, "Pluto", "Pluto - 0001.cbz"), page)
	writeCBZ(t, filepath.Join(root, ".Trash-1000", "x", "Gone V001.cbz"), page)
	os.WriteFile(filepath.Join(root, "2026_errors.txt"), nil, 0o644)
	return testApp(t, root), root
}

func testApp(t *testing.T, root string) *App {
	t.Helper()
	a, err := openApp(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.db.Close() })
	if err := a.addLibrary(root); err != nil {
		t.Fatal(err)
	}
	return a
}

func mustScan(t *testing.T, l *App) *ScanResult {
	t.Helper()
	r, err := l.Scan()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// snapshot records everything a scan must leave alone.
func snapshot(t *testing.T, root string) map[string]string {
	out := map[string]string{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		i, _ := d.Info()
		out[p] = i.Mode().String() + i.ModTime().String()
		return nil
	})
	return out
}

func TestScan(t *testing.T) {
	l, root := testLibrary(t)
	before := snapshot(t, root)
	if r := mustScan(t, l); r.Files != 4 || r.Added != 4 {
		t.Fatalf("first scan: %+v", r)
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Error("the scan changed the library")
	}
	s, err := l.Series()
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 2 || s[0].Path != filepath.Join(root, "Akira") || s[0].Volumes != 1 || s[0].Chapters != 1 || s[0].Others != 1 {
		t.Fatalf("series: %+v", s)
	}
	if r := mustScan(t, l); r.Added+r.Changed+r.Removed != 0 {
		t.Fatalf("an unchanged library was rewritten: %+v", r)
	}
	writeCBZ(t, filepath.Join(root, "Akira", "Akira V001.cbz"), map[string]string{"longer_name.gif": gifPage})
	os.Remove(filepath.Join(root, "Pluto", "Pluto - 0001.cbz"))
	if r := mustScan(t, l); r.Changed != 1 || r.Removed != 1 {
		t.Fatalf("third scan: %+v", r)
	}
}

func TestScanKeepsIndexWhenDiskIsGone(t *testing.T) {
	l, root := testLibrary(t)
	mustScan(t, l)

	if os.Getuid() != 0 {
		locked := filepath.Join(root, "Pluto")
		os.Chmod(locked, 0)
		r := mustScan(t, l)
		os.Chmod(locked, 0o755)
		if r.Removed != 0 || len(r.Errors) != 1 || r.Files != 4 {
			t.Errorf("unreadable series: %+v", r)
		}
	}
	for _, d := range []string{"Akira", "Pluto"} { // an unmounted share is an empty folder
		os.RemoveAll(filepath.Join(root, d))
	}
	if _, err := l.Scan(); err == nil {
		t.Error("an empty library must not be accepted")
	}
	if s, _ := l.Series(); len(s) != 2 {
		t.Errorf("index lost: %+v", s)
	}
}

// A large folder must show at once: what is inside new archives comes later.
func TestQuickFolder(t *testing.T) {
	a, root := testLibrary(t)
	dir := filepath.Join(root, "Akira")
	read := func(quick bool) (files []FileInfo) {
		t.Helper()
		files, dirs, err := a.readFolder(dir, quick)
		if err != nil || len(files) != 2 || len(dirs) != 1 {
			t.Fatalf("%+v %+v %v", files, dirs, err)
		}
		return files
	}
	for _, f := range read(true) {
		if !f.Pending || f.Pages != 0 || f.Problems == nil {
			t.Errorf("nobody read %s yet: %+v", f.Name, f)
		}
	}
	for _, quick := range []bool{false, true} { // the second time it is known
		for _, f := range read(quick) {
			if f.Pending || f.Pages == 0 {
				t.Errorf("quick %v: %+v", quick, f)
			}
		}
	}
	p := read(true)[0].Path
	writeCBZ(t, p, map[string]string{"1.gif": gifPage, "2.gif": gifPage, "3.gif": gifPage})
	if f := read(true); !f[0].Pending || f[1].Pending {
		t.Errorf("only the file that changed is unknown: %+v", f)
	}
}

func TestHealth(t *testing.T) {
	a, root := testLibrary(t)
	writeCBZ(t, filepath.Join(root, "Pluto", "Pluto - 0001_OLD.cbz"), map[string]string{"1.gif": gifPage})
	writeCBZ(t, filepath.Join(root, "Pluto", "Pluto.cbz"), map[string]string{"notes.txt": "x"})
	mustScan(t, a)
	if err := a.update(func(s *Settings) { s.PerVolume = 1 }); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.readFolder(filepath.Join(root, "Pluto"), false); err != nil {
		t.Fatal(err)
	}
	h, err := a.health()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"damaged": 1, "backup": 1, "names": 1, "cbr": 0, "merge": 2, "wide": 0} {
		if l := h.(map[string]any)["issues"].(map[string]issues)[name]; l.Count != want || len(l.Rows) != want {
			t.Errorf("%s: %+v", name, l)
		}
	}
}

// Folders named like archives open well and fail when they are read, which is
// how a share that goes away behaves.
func TestDiskErrorsAreNotProblemsOfTheFile(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	for _, name := range []string{"S - 0001.cbz", "S - 0002.cbr"} {
		p := filepath.Join(root, "S", name)
		writeCBZ(t, filepath.Join(p, "x"), nil)
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if i, err := a.info(p, st); err == nil {
			t.Errorf("info: %+v", i)
		}
		id, err := a.enqueue("validate", "", name, []string{p}, Params{Deep: true})
		if err != nil {
			t.Fatal(err)
		}
		if r := waitJob(t, a, id); r[0].state != "error" || len(r[0].Problems) != 0 {
			t.Errorf("validate: %+v", r)
		}
	}
	var n int
	if a.db.QueryRow(`SELECT COUNT(*) FROM info`).Scan(&n); n != 0 {
		t.Errorf("%d results were stored", n)
	}
}

func TestLibrariesMustNotOverlap(t *testing.T) {
	a, root := testLibrary(t)
	other := t.TempDir()
	if err := a.addLibrary(filepath.Join(root, "Akira")); !errors.Is(err, userError("nestedlibrary")) {
		t.Errorf("a folder inside a library: %v", err)
	}
	for _, p := range []string{root, other, other} { // again is no mistake
		if err := a.addLibrary(p); err != nil {
			t.Error(err)
		}
	}
	if err := a.addLibrary(filepath.Join(root, "none")); err == nil {
		t.Error("a folder that does not exist")
	}
	if err := a.addLibrary(filepath.Join(root, "2026_errors.txt")); err == nil {
		t.Error("a file is no library")
	}
	mustScan(t, a)
	if err := a.removeLibrary(root); err != nil {
		t.Fatal(err)
	}
	if l := a.Settings().Libraries; len(l) != 1 || l[0] != other {
		t.Errorf("%v", l)
	}
	if s, _ := a.Series(); len(s) != 0 {
		t.Errorf("series of a removed library: %+v", s)
	}
	if err := a.addLibrary(filepath.Join(root, "Akira")); err != nil {
		t.Errorf("nothing overlaps any more: %v", err)
	}
	if err := a.addLibrary(root); !errors.Is(err, userError("nestedlibrary")) {
		t.Errorf("a folder around a library: %v", err)
	}
}

// duringScan runs f while a library of many series is being read.
func duringScan(t *testing.T, a *App, f func()) {
	t.Helper()
	ended := make(chan error, 1)
	go func() { _, err := a.Scan(); ended <- err }()
	for running := false; !running; {
		a.mu.Lock()
		running = a.scanning
		a.mu.Unlock()
	}
	f()
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

func manySeries(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for n := range 400 {
		dir := filepath.Join(root, fmt.Sprint("S", n))
		os.Mkdir(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "S - 0001.cbz"), nil, 0o644)
	}
	return root
}

func TestLibraryRemovedWhileScanned(t *testing.T) {
	root := manySeries(t)
	a := testApp(t, root)
	duringScan(t, a, func() {
		if err := a.removeLibrary(root); err != nil {
			t.Error(err)
		}
	})
	if s, _ := a.Series(); len(s) != 0 {
		t.Errorf("%d series of a library that is gone", len(s))
	}
	// Those an earlier version left.
	a.db.Exec(`INSERT INTO files VALUES ('/old/S/S V001.cbz', '/old', '/old/S', 'volume', 1, 1, 1)`)
	mustScan(t, a)
	if s, _ := a.Series(); len(s) != 0 {
		t.Errorf("%+v", s)
	}
}

func TestLibraryAddedWhileScanning(t *testing.T) {
	a := testApp(t, manySeries(t))
	other := t.TempDir()
	writeCBZ(t, filepath.Join(other, "New", "New V001.cbz"), map[string]string{"a.gif": gifPage})
	duringScan(t, a, func() {
		if err := a.addLibrary(other); err != nil {
			t.Error(err)
		}
		a.scanAndLog() // as the page does: refused, or a scan of its own
	})
	if s, _ := a.Series(); len(s) != 401 {
		t.Errorf("%d series", len(s))
	}
}

func TestJobForALinkedLibrary(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "link")
	writeCBZ(t, filepath.Join(dir, "real", "S", "S V001.cbz"), map[string]string{"a.gif": gifPage})
	if err := os.Symlink(filepath.Join(dir, "real"), root); err != nil {
		t.Skip(err)
	}
	a := testApp(t, root)
	mustScan(t, a)
	every := func(string) bool { return true }
	got, err := a.expand([]string{root}, every, "1")
	if err != nil || len(got) != 1 || got[0] != filepath.Join(root, "S", "S V001.cbz") {
		t.Errorf("%v %v", got, err)
	}
	// A link anywhere else is still refused.
	os.Symlink(filepath.Join(dir, "real", "S"), filepath.Join(dir, "real", "T"))
	if _, err := a.expand([]string{filepath.Join(root, "T")}, every, "1"); !errors.Is(err, errForbidden) {
		t.Errorf("a link in the library: %v", err)
	}
}

// A share that is mounted later must not keep the server from starting.
func TestKnownLibraryMayBeOffline(t *testing.T) {
	a, root := testLibrary(t)
	mustScan(t, a)
	if err := os.Rename(root, root+"-away"); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(root+"-away", root)
	if err := a.addLibrary(root); err != nil {
		t.Errorf("a remembered library: %v", err)
	}
	if _, err := a.Scan(); err == nil {
		t.Error("the scan should say that the library is missing")
	}
	if s, _ := a.Series(); len(s) != 2 {
		t.Errorf("the index must stay: %+v", s)
	}
}
