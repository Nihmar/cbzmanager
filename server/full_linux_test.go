package main

import (
	"crypto/rand"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
)

// fullDisk makes every write beyond 4 MB fail, as a full disk does.
func fullDisk(t *testing.T) {
	t.Helper()
	signal.Ignore(syscall.SIGXFSZ)
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 4 << 20, Max: old.Max}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old)
		signal.Reset(syscall.SIGXFSZ)
	})
}

func TestFullDisk(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	dir := filepath.Join(root, "S")
	p := filepath.Join(dir, "S - 0001.cbz")
	writeCBZ(t, p, map[string]string{"1.gif": gifPage})
	original := read(t, p)
	fullDisk(t)
	large := make([]byte, 5<<20)

	for _, permanent := range []bool{false, true} {
		if err := a.replace(1, "webp", p, "", large, permanent); err == nil {
			t.Error("the disk was full")
		}
		if read(t, p) != original {
			t.Fatal("the original is lost")
		}
	}
	if err := a.create(filepath.Join(dir, "S V001.cbz"), large); err == nil {
		t.Error("the disk was full")
	}
	if got := listing(t, dir); len(got) != 1 {
		t.Errorf("half a file was left: %v", got)
	}
	for _, table := range []string{"trash", "writes"} {
		var n int
		if a.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}
	if err := a.replace(1, "webp", p, "", []byte("small"), false); err != nil || read(t, p) != "small" {
		t.Errorf("there was room for this one: %v", err)
	}
}

// All the volumes or none: the chapters stay when the last one does not fit.
func TestFullDiskDuringAMerge(t *testing.T) {
	a, dir, plan := mergeFixture(t)
	large := make([]byte, 5<<20)
	rand.Read(large) // nothing to compress
	p := filepath.Join(dir, "S - 0005.cbz")
	writeCBZ(t, p, map[string]string{"1.gif": gifPage + string(large)})
	st, _ := os.Stat(p)
	plan.Volumes[2].Etags[0] = etagOf(st)
	fullDisk(t)
	startLanes(t, a)
	id, err := enqueueMerge(a, dir, plan, 1)
	if err != nil {
		t.Fatal(err)
	}
	items := waitJob(t, a, id)
	if items[2].state != "error" || items[0].Note != "undone" {
		t.Errorf("%+v", items)
	}
	if got := listing(t, dir); len(got) != 6 {
		t.Errorf("%v", got)
	}
}
