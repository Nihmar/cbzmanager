package main

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

func TestPlanNames(t *testing.T) {
	type names map[string]string // old name: new name, or the note
	for title, c := range map[string]struct {
		series  string
		drop    bool
		volumes bool
		want    names
	}{
		"chapters and volumes": {"", false, false, names{
			"Akira - 1.cbz": "Akira - 0001.cbz", "Akira - 010.5.cbz": "Akira - 0010_5.cbz", "Akira - 0011_15.cbz": "same",
			"Akira - Ch. 12.cbz": "Akira - 0012.cbz", "Akira - Episode 13.CBR": "Akira - 0013.CBR", "Akira - 0014_.cbz": "Akira - 0014.cbz",
			"Akira - 0015-0015.cbz": "Akira - 0015.cbz", "Akira - 00016.cbz": "Akira - 0016.cbz", "Akira - 12345.cbz": "same",
			"Akira V1.cbz": "Akira V001.cbz", "Akira - Vol. 2.cbz": "Akira V002.cbz", "Akira_v03.cbz": "Akira V003.cbz", "Akira V004.cbz": "same",
			"Akira - SP1.cbz": "Akira - SP01.cbz", "Akira - Special 2.cbz": "Akira - SP02.cbz", "Akira - 0.cbz": "Akira - 0000.cbz",
			"Akira - Prologue.cbz": "same", "Akira - .cbz": "unknown", "Akira.cbz": "unknown", "Akira - 0001_OLD.cbz": "unknown", "Other - TPB.cbz": "unknown",
		}},
		"titles": {"", false, false, names{
			"Tex 003 - Fuorilegge.cbz": "Akira - 0003 - Fuorilegge.cbz", "Tex 110 - 1880.cbz": "Akira - 0110 - 1880.cbz",
			"Dylan - 0254 Vite in gioco.cbz": "Akira - 0254 - Vite in gioco.cbz", "Me - 0001-EPISODE0001.cbz": "Akira - 0001 - EPISODE0001.cbz",
		}},
		"no titles": {" Tex ", true, false, names{
			"Tex 003 - Fuorilegge.cbz": "Tex - 0003.cbz", "Tex 016 - Il fuoco!.cbz": "Tex - 0016.cbz", "Tex - 0017.cbz": "same",
		}},
		"chapters that are volumes": {"", false, true, names{
			"Akira - 0001.cbz": "Akira V001.cbz", "Akira - Ch. 2.cbr": "Akira V002.cbr", "Akira - 1003.cbz": "Akira V1003.cbz", "Akira - 0.cbz": "Akira V000.cbz",
			"Tex 004 - Fuorilegge.cbz": "Akira V004.cbz", "Tex 005 - 1880.cbz": "Akira V005.cbz", "Me - 0006 Vite in gioco.cbz": "Akira V006.cbz",
			"Akira V007.cbz": "same", "Akira - 7.cbz": "conflict", "Akira - 0008.cbz": "conflict", "Akira - 08.cbz": "conflict",
			"Akira - 0039_2022.cbz": "Akira V039.cbz", "Akira - 0040_1999.cbz": "Akira V040.cbz", "Akira - 0041_2020.cbz": "conflict", "Akira - 0041_2021.cbz": "conflict",
			"Akira - 0042_2150.cbz": "unknown", "Akira - 0043_2022_1.cbz": "unknown",
			"Akira - 0010_5.cbz": "unknown", "Akira - 0092_0001.cbz": "unknown", "Akira - SP01.cbz": "unknown", "Akira - Prologue.cbz": "unknown", "Akira - 0009_OLD.cbz": "unknown",
		}},
		"names taken": {"", false, false, names{
			"A - 0001.cbz": "conflict", "B - 0001.cbz": "conflict", "C - 2.cbz": "conflict", "akira - 0002.cbz": "conflict", "akira - 0003.cbz": "Akira - 0003.cbz",
		}},
	} {
		dir := filepath.Join(t.TempDir(), "Akira")
		var files []string
		for old := range c.want {
			files = append(files, filepath.Join(dir, old))
			writeCBZ(t, files[len(files)-1], nil)
		}
		plan, err := planNames(files, Params{Series: c.series, Titles: !c.drop, Volumes: c.volumes})
		if err != nil {
			t.Fatal(title, err)
		}
		for _, n := range plan {
			got := n.Name
			if n.Note != "" {
				got = n.Note
			}
			if old := filepath.Base(n.Path); got != c.want[old] {
				t.Errorf("%s: %s: got %q, want %q", title, old, got, c.want[old])
			}
		}
		if _, err := planNames(files, Params{Series: "a/b"}); !errors.Is(err, userError("badname")) {
			t.Errorf("a series cannot name a folder: %v", err)
		}
	}
	if _, err := planNames(nil, Params{}); !errors.Is(err, userError("nofiles")) {
		t.Error(err)
	}
}

func TestRenameFolderAndBack(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	defer startLanes(t, a)()
	dir := filepath.Join(root, "Tex Willer")
	old := []string{"Tex 001 - La mano rossa.cbz", "Tex 002 - Uno.cbz", "Tex Willer - 0003.cbz", "note.cbz"}
	var files []string
	for _, n := range old {
		files = append(files, filepath.Join(dir, n))
		writeCBZ(t, files[len(files)-1], map[string]string{"1.gif": gifPage})
	}
	mustScan(t, a)
	if _, _, err := a.readFolder(dir, false); err != nil {
		t.Fatal(err)
	}
	id, err := a.addJob("rename", "", files, Params{})
	if err != nil {
		t.Fatal(err)
	}
	renamed := func() {
		t.Helper()
		if l := waitJob(t, a, id); len(l) != 2 || l[0].state != "ok" || l[1].state != "ok" || l[1].Output != filepath.Join(dir, "Tex Willer - 0002.cbz") {
			t.Fatalf("%+v", l)
		}
	}
	renamed()
	want := []string{"Tex Willer - 0001.cbz", "Tex Willer - 0002.cbz", "Tex Willer - 0003.cbz", "note.cbz"}
	if got := listing(t, dir); !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
	now, _, err := a.readFolder(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range now {
		if f.Pending {
			t.Errorf("what was known about %s is lost", f.Name)
		}
	}
	for _, f := range files[2:] { // nothing to do is said at once
		if _, err := a.addJob("rename", "", []string{f}, Params{}); !errors.Is(err, userError("nofiles")) {
			t.Errorf("%s: %v", f, err)
		}
	}

	// A crash between the renaming and the note about it.
	a.db.Exec(`UPDATE job_items SET state = '', result = ''`)
	a.db.Exec(`UPDATE jobs SET state = 'queued', finished = 0`)
	a.poke()
	renamed()

	if err := a.control(id, "undo"); err != nil {
		t.Fatal(err)
	}
	waitJob(t, a, id+1)
	if got := listing(t, dir); !slices.Equal(got, old) {
		t.Errorf("%v", got)
	}
	if err := a.control(99, "undo"); err == nil {
		t.Error("there is no such job")
	}
}

// Only the chosen chapters become volumes, the index knows at once, and it can
// be undone.
func TestChaptersToVolumes(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	defer startLanes(t, a)()
	dir := filepath.Join(root, "Akira")
	old := []string{"Akira - 0001.cbz", "Akira - 0002.cbz", "Akira - 0003.cbz"}
	var files []string
	for _, n := range old {
		files = append(files, filepath.Join(dir, n))
		writeCBZ(t, files[len(files)-1], map[string]string{"1.gif": gifPage})
	}
	mustScan(t, a)
	id, err := a.addJob("rename", "", files[:2], Params{Volumes: true})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, a, id)
	if got := listing(t, dir); !slices.Equal(got, []string{"Akira - 0003.cbz", "Akira V001.cbz", "Akira V002.cbz"}) {
		t.Errorf("%v", got)
	}
	var volumes int
	a.db.QueryRow(`SELECT count(*) FROM files WHERE kind = 'volume' AND number IN (1, 2)`).Scan(&volumes)
	if volumes != 2 {
		t.Errorf("the index knows %d volumes", volumes)
	}
	if err := a.control(id, "undo"); err != nil {
		t.Fatal(err)
	}
	waitJob(t, a, id+1)
	if got := listing(t, dir); !slices.Equal(got, old) {
		t.Errorf("%v", got)
	}
}
