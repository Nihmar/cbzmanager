package main

import (
	"path/filepath"
	"testing"
)

func TestShelves(t *testing.T) {
	a, root := testLibrary(t)
	akira := filepath.Join(root, "Akira")
	writeCBZ(t, filepath.Join(akira, "Akira V010.cbz"), map[string]string{"1.gif": gifPage})
	writeCBZ(t, filepath.Join(akira, "Akira V003.cbz"), map[string]string{"1.gif": gifPage})
	mustScan(t, a)
	if err := a.setDirection(akira, Direction{Chosen: leftToRight}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.readFolder(akira, false); err != nil {
		t.Fatal(err)
	}
	all, err := a.shelves("")
	if err != nil || len(all) != 1 { // Pluto has no volumes
		t.Fatalf("%+v %v", all, err)
	}
	s := all[0]
	if s.Name != "Akira" || !s.LTR || len(s.Volumes) != 3 || s.Volumes[1].Number != 3 || s.Volumes[2].Number != 10 {
		t.Errorf("%+v", s)
	}
	if v := s.Volumes[0]; v.Pages != 2 || v.Etag == "" || v.Path != filepath.Join(akira, "Akira V001.cbz") {
		t.Errorf("%+v", v)
	}
	if one, _ := a.shelves(filepath.Join(akira, "Volumes")); len(one) != 1 || one[0].Path != akira {
		t.Errorf("from a folder of the series: %+v", one)
	}
	if one, _ := a.shelves(filepath.Join(root, "Pluto")); len(one) != 0 {
		t.Errorf("%+v", one)
	}
	list, _ := a.Series()
	var size int64
	a.db.QueryRow(`SELECT SUM(size) FROM files WHERE path IN (SELECT path FROM info)`).Scan(&size)
	if list[0].PerPage != size/6 || list[1].PerPage != 0 || size == list[0].Size {
		t.Errorf("a page: %+v", list)
	}
	if list[0].Pages != 6 || list[1].Pages != 0 { // nobody looked into the special nor into Pluto
		t.Errorf("pages: %+v", list)
	}
}
