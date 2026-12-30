package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDivide(t *testing.T) {
	for _, c := range []struct {
		n    int
		per  float64
		o    MergeOptions
		want []int
	}{
		{26, 7, MergeOptions{}, []int{7, 7, 7}},
		{26, 7, MergeOptions{Force: true}, []int{7, 7, 12}},
		{5, 7, MergeOptions{}, nil},
		{5, 7, MergeOptions{Force: true}, []int{5}},
		{14, 7, MergeOptions{Force: true}, []int{7, 7}},
		{10, 3.75, MergeOptions{}, []int{3, 3}}, // 10/3.75 is 2, though 3 would fit three times
		{10, 3.75, MergeOptions{Force: true}, []int{3, 7}},
		{10, 7, MergeOptions{List: []int{3, 4}}, []int{3, 4}},
		{10, 7, MergeOptions{List: []int{3, 4, 9, 1}}, []int{3, 4}},
		{0, 7, MergeOptions{Force: true}, nil},
	} {
		if got := divide(c.n, c.per, c.o); !slices.Equal(got, c.want) {
			t.Errorf("%d by %v %+v: %v, want %v", c.n, c.per, c.o, got, c.want)
		}
	}
}

func TestCollectChapters(t *testing.T) {
	names := []string{"S - SP02.cbz", "S - 0010.cbz", "S - 0009_2.cbz", "S - 0009.cbz", "S - Omake.cbz", "S - 0011_OLD.cbz",
		"S V001.cbz", "S V002.cbz", "S V009_OLD.cbz", "S - 0012.cbr", "S-X - 0001.cbz", "S x V005.cbz"}
	var got []string
	for _, c := range collectChapters(names, "S") {
		got = append(got, fmt.Sprintf("%d:%s", c.Number, seriesTag(c.Name)))
	}
	if want := []string{"9:0009", "9:0009_2", "10:0010", "11:Omake", "12:SP02"}; !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
	if n, high := volumesOf(names, "S"); n != 2 || high != 2 {
		t.Errorf("volumes: %d %d", n, high)
	}
	if per := perVolume(names, "S"); per != 4 {
		t.Errorf("per volume: %v", per)
	}
	if got := mergeSeries(names); !slices.Equal(got, []string{"S", "S-X"}) {
		t.Errorf("series: %v", got)
	}
}

func seriesTag(name string) string {
	return strings.TrimSuffix(name[strings.LastIndex(name, " - ")+3:], ".cbz")
}

func TestSuggest(t *testing.T) {
	covers := make([]bool, 26)
	for _, i := range []int{1, 6, 7, 12, 17, 22} { // 7 is a coloured page
		covers[i-1] = true
	}
	if got := suggest(covers); !slices.Equal(got, []int{5, 6, 5, 5, 5}) {
		t.Errorf("%v", got)
	}
	if got := suggest(make([]bool, 26)); got != nil {
		t.Errorf("no covers: %v", got)
	}
}

// mergeFixture makes six chapters of two pages and plans three volumes.
func mergeFixture(t *testing.T) (*App, string, *MergePlan) {
	root := t.TempDir()
	a := testApp(t, root)
	dir := filepath.Join(root, "S")
	for n := 1; n <= 6; n++ {
		writeCBZ(t, filepath.Join(dir, fmt.Sprintf("S - %04d.cbz", n)), map[string]string{
			"b.GIF": gifPage + fmt.Sprint(n, "b"), "a.gif": gifPage + fmt.Sprint(n, "a"), "credits.txt": "x", "ComicInfo.xml": "<ComicInfo/>"})
	}
	names, _ := archiveNames(dir)
	plan, err := planMerge(dir, "S", names, collectChapters(names, "S"), []int{2, 2, 2})
	if err != nil {
		t.Fatal(err)
	}
	plan.Info = true
	return a, dir, plan
}

func TestMerge(t *testing.T) {
	a, dir, plan := mergeFixture(t)
	// The server stopped after writing the first volume, before noting it: the
	// file is there already, and equal to what the job will make.
	os.Rename(filepath.Join(dir, "S - 0006.cbz"), filepath.Join(dir, "x"))
	id, err := enqueueMerge(a, dir, plan, 0)
	if err != nil {
		t.Fatal(err)
	}
	stop := startLanes(t, a)
	waitJob(t, a, id)
	stop()
	os.Rename(filepath.Join(dir, "x"), filepath.Join(dir, "S - 0006.cbz"))
	data, err := buildVolume(t, plan.Volumes[0], plan)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "S V001.cbz"), data, 0o644)
	startLanes(t, a)
	id, err = enqueueMerge(a, dir, plan, 0)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, a, id)
	names, _ := archiveNames(dir)
	if !slices.Equal(names, []string{"S V001.cbz", "S V002.cbz", "S V003.cbz"}) {
		t.Fatalf("%v", names)
	}
	ar, _ := openArchive(filepath.Join(dir, "S V002.cbz"))
	defer ar.Close()
	var got []string
	for _, e := range ar.entries {
		b, _ := e.bytes()
		got = append(got, e.name+" "+strings.TrimPrefix(string(b), gifPage))
	}
	if want := []string{"page_001.gif 3a", "page_002.gif 3b", "page_003.gif 4a", "page_004.gif 4b"}; !slices.Equal(got[:4], want) {
		t.Errorf("%v", got)
	}
	for _, s := range []string{"<Number>3-4</Number>", "<Volume>2</Volume>", "<Title>S Vol.2</Title>", "<PageCount>4</PageCount>"} {
		if !strings.Contains(got[4], s) {
			t.Errorf("ComicInfo lacks %s: %s", s, got[4])
		}
	}
	if n, err := a.undoMerge(fmt.Sprint(id)); n != 6 || err != nil {
		t.Errorf("undo: %d %v", n, err)
	}
	if names, _ := archiveNames(dir); len(names) != 6 || names[0] != "S - 0001.cbz" {
		t.Errorf("after undoing: %v", names)
	}
}

// finishedMerge gives the folder of the fixture after merging it.
func finishedMerge(t *testing.T) (a *App, dir string, id int64) {
	t.Helper()
	a, dir, plan := mergeFixture(t)
	stop := startLanes(t, a)
	id, err := enqueueMerge(a, dir, plan, 0)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, a, id)
	stop()
	if names, _ := archiveNames(dir); len(names) != 3 {
		t.Fatalf("after merging: %v", names)
	}
	return a, dir, id
}

// A volume is the only copy of a chapter that already left the trash.
func TestUndoKeepsVolumesWithMissingChapters(t *testing.T) {
	a, dir, id := finishedMerge(t)
	if n, err := a.purge(`path = ?`, filepath.Join(dir, "S - 0003.cbz")); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	n, err := a.undoMerge(fmt.Sprint(id))
	if n != 5 || !errors.Is(err, userError("volumekept")) {
		t.Errorf("undo: %d %v", n, err)
	}
	want := []string{"S - 0001.cbz", "S - 0002.cbz", "S - 0004.cbz", "S - 0005.cbz", "S - 0006.cbz", "S V002.cbz"}
	if names, _ := archiveNames(dir); !slices.Equal(names, want) {
		t.Errorf("%v", names)
	}
}

func TestForgottenMergeCanBeUndone(t *testing.T) {
	a, dir, id := finishedMerge(t)
	if err := a.control(id, "forget"); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.status(); len(v.(map[string]any)["recent"].([]*Job)) != 0 {
		t.Error("the job is still in the list")
	}
	if !a.isMerge(fmt.Sprint(id)) {
		t.Fatal("nothing knows any more that this was a merge")
	}
	if n, err := a.undoMerge(fmt.Sprint(id)); n != 6 || err != nil {
		t.Errorf("undo: %d %v", n, err)
	}
	if names, _ := archiveNames(dir); len(names) != 6 || names[0] != "S - 0001.cbz" {
		t.Errorf("%v", names)
	}
	if err := a.tidyJobs(); err != nil {
		t.Fatal(err)
	}
	if j, _ := a.jobs(`1`); len(j) != 0 {
		t.Error("with nothing left to undo the job should go")
	}
}

func buildVolume(t *testing.T, v VolumePlan, plan *MergePlan) ([]byte, error) {
	var pages []entry
	for _, p := range v.Chapters {
		ar, err := openArchive(p)
		if err != nil {
			return nil, err
		}
		t.Cleanup(ar.Close)
		pages = append(pages, ar.pages()...)
	}
	number(pages, 3)
	return buildZip(append(pages, volumeInfo(plan.Series, v.Number, v.First, v.Last, len(pages)).entry()))
}

func TestMergeIsAllOrNothing(t *testing.T) {
	a, dir, plan := mergeFixture(t)
	check := func(when string) {
		t.Helper()
		if names, _ := archiveNames(dir); len(names) != 6 || names[0] != "S - 0001.cbz" {
			t.Errorf("%s: %v", when, names)
		}
	}
	stop := startLanes(t, a)

	os.WriteFile(filepath.Join(dir, "S V003.cbz"), []byte("not ours"), 0o644)
	id, _ := enqueueMerge(a, dir, plan, 0)
	waitJob(t, a, id)
	if read(t, filepath.Join(dir, "S V003.cbz")) != "not ours" {
		t.Error("an existing volume was touched")
	}
	os.Remove(filepath.Join(dir, "S V003.cbz"))
	check("a volume exists already")

	good := plan.Volumes[2].Etags[1]
	plan.Volumes[2].Etags[1] = "changed"
	id, _ = enqueueMerge(a, dir, plan, 0)
	waitJob(t, a, id)
	check("a chapter changed")
	if j, _ := a.jobs(`id = ?`, id); j[0].Counts.Error != "undone" {
		t.Errorf("%+v", j[0].Counts)
	}
	plan.Volumes[2].Etags[1] = good

	// Cancelled while the last volume is being written.
	reached := make(chan struct{})
	stop()
	op := operations["merge"]
	defer func() { operations["merge"] = op }()
	slow := op
	slow.files = 1
	slow.run = func(t *task, p string) (Result, error) {
		if t.n == 2 {
			close(reached)
			<-t.ctx.Done()
		}
		return op.run(t, p)
	}
	operations["merge"] = slow
	stop = startLanes(t, a)
	defer stop() // before the map changes again
	id, _ = enqueueMerge(a, dir, plan, 0)
	<-reached
	if _, err := os.Stat(filepath.Join(dir, "S V002.cbz")); err != nil {
		t.Error("the second volume should exist by now")
	}
	if err := a.control(id, "cancel"); err != nil {
		t.Fatal(err)
	}
	for a.isRunning(id) {
	}
	check("cancelled")
}

func (a *App) isRunning(id int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running[id] != nil
}

func TestPartialNewFile(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	dir := filepath.Join(root, "S")
	os.Mkdir(dir, 0o755)
	half, whole := filepath.Join(dir, "S V001.cbz"), filepath.Join(dir, "S V002.cbz")
	os.WriteFile(half, []byte("ne"), 0o644)
	os.WriteFile(whole, []byte("new"), 0o644)
	for _, p := range []string{half, whole} {
		a.db.Exec(`INSERT INTO writes VALUES (?, 3, '11507a0e2f5e69d5dfa40a62a1bd7b6ee57e6bcd85c67c9b8431b36fff21c437')`, p)
	}
	if err := a.dropPartial(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(half); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a partial file must not stay among the good ones")
	}
	if read(t, whole) != "new" {
		t.Error("a complete file must stay")
	}
	if err := a.create(whole, []byte("x")); !errors.Is(err, fs.ErrExist) || read(t, whole) != "new" {
		t.Errorf("create must never replace: %v", err)
	}
}

func TestComicInfo(t *testing.T) {
	src := "\ufeff<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><ComicInfo xmlns:xsi=\"x\"><Series>A &amp; B</Series><Title> </Title>" +
		"<Pages><Page Image=\"0\" Type=\"FrontCover\" /></Pages><Review a=\"1\">good</Review><Number>3</Number></ComicInfo>"
	c, err := parseComicInfo([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Fields) != 2 || c.Fields["Series"] != "A & B" {
		t.Errorf("%v", c.Fields)
	}
	c.Fields["Writer"] = "<é>"
	out := string(c.bytes())
	for _, s := range []string{"<Series>A &amp; B</Series>", "<Writer>&lt;é&gt;</Writer>", `<Page Image="0" Type="FrontCover" />`, `<Review a="1">good</Review>`} {
		if !strings.Contains(out, s) {
			t.Errorf("lacks %s:\n%s", s, out)
		}
	}
	if again, err := parseComicInfo([]byte(out)); err != nil || string(again.bytes()) != out {
		t.Errorf("not stable: %v", err)
	}
	if _, err := parseComicInfo([]byte("nonsense")); err == nil {
		t.Error("nonsense must be refused")
	}
}

func enqueueMerge(a *App, dir string, plan *MergePlan, cores int) (int64, error) {
	return a.enqueue("merge", "user", plan.Series, plan.targets(dir), Params{Cores: cores, Merge: plan})
}
