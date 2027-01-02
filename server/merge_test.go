package main

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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

func TestVolumesOf(t *testing.T) {
	for _, c := range []struct {
		names          []string
		count, highest int
	}{
		{nil, 0, 0},
		{[]string{"S V001.cbz", "S V003.cbz", "S V002 bis.cbz", "T V009.cbz", "S - 0020.cbz"}, 2, 3},
		{[]string{"S V001.cbr", "S V002.cbr", "S - 0015.cbz"}, 2, 2},
		{[]string{"S V001.cbr", "S V001.cbz", "S V002.cbr"}, 2, 2}, // one was converted
	} {
		if count, highest := volumesOf(c.names, "S"); count != c.count || highest != c.highest {
			t.Errorf("%v: %d %d", c.names, count, highest)
		}
	}
}

func TestSuggest(t *testing.T) {
	for _, c := range []struct {
		covers string // the grade of every chapter
		want   []int
	}{
		{"20000221000200002000020000", []int{5, 6, 5, 5, 5}}, // two coloured pages after a cover
		{"10010010", []int{3, 5}},                            // two chapters are no volume
		{"0000120000", []int{5, 5}},                          // the second looks more like a cover
		{"0120000000", nil},
		{"0000210000", []int{4, 6}},
		{"0000100000", nil}, {"1000000000", nil}, {"0000000000", nil}, {"", nil},
	} {
		grades := []int{}
		for _, r := range c.covers {
			grades = append(grades, int(r-'0'))
		}
		if got := suggest(grades); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.covers, got, c.want)
		}
	}
}

func TestOnlyCovers(t *testing.T) {
	first := []string{"a", "b", "ad", "ad", "e", "f", "g", "h", "i", "j"}
	if got := onlyCovers([]int{2, 0, 1, 1, 0, 1, 0, 0, 0, 0}, first); !slices.Equal(got, []int{2, 0, 0, 0, 0, 1, 0, 0, 0, 0}) {
		t.Errorf("a repeated page is no cover: %v", got)
	}
	if got := onlyCovers([]int{2, 2, 1, 1, 1, 0, 0, 0, 0, 0}, first); slices.Max(got) != 0 {
		t.Errorf("a coloured series: %v", got)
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

func TestUndoFindsRenamedVolumes(t *testing.T) {
	a, dir, id := finishedMerge(t)
	startLanes(t, a)
	first, second := filepath.Join(dir, "S V001.cbz"), filepath.Join(dir, "S V002.cbz")
	if _, err := a.rename(first, "Other V001.cbz"); err != nil {
		t.Fatal(err)
	}
	job, err := a.enqueue("rename", "", "S", []string{second}, Params{Names: []string{"Other V002.cbz"}})
	if err != nil {
		t.Fatal(err)
	}
	if r := waitJob(t, a, job); r[0].path != second {
		t.Errorf("a renaming must remember the old name: %+v", r)
	}
	if n, err := a.undoMerge(fmt.Sprint(id)); n != 6 || err != nil {
		t.Errorf("undo: %d %v", n, err)
	}
	if names, _ := archiveNames(dir); len(names) != 6 || names[0] != "S - 0001.cbz" {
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

// The chapters leave after a merge, so a broken page has to stop it: here one cut
// short, which only decoding it can tell.
func TestMergeRefusesDamagedPages(t *testing.T) {
	a, dir, plan := mergeFixture(t)
	startLanes(t, a)
	p := filepath.Join(dir, "S - 0004.cbz")
	whole := photo(1)
	merge := func(second string) []item {
		t.Helper()
		writeCBZ(t, p, map[string]string{"1.png": whole, "2.png": second})
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		plan.Volumes[1].Etags[1], plan.Sources = etagOf(st), "delete"
		id, err := enqueueMerge(a, dir, plan, 0)
		if err != nil {
			t.Fatal(err)
		}
		return waitJob(t, a, id)
	}
	r := merge(whole[:len(whole)/2])
	if b := r[1].Problems; r[1].state != "error" || len(b) != 1 || b[0].Page != 2 || b[0].Name != "S - 0004.cbz: 2.png" {
		t.Errorf("%+v", r)
	}
	if names, _ := archiveNames(dir); len(names) != 6 || names[0] != "S - 0001.cbz" {
		t.Errorf("after a refusal: %v", names)
	}
	st, _ := os.Stat(p)
	if i, err := a.info(p, st); err != nil || i.Depth != "deep" || len(i.Problems) != 1 {
		t.Errorf("the damaged chapter is not remembered: %+v %v", i, err)
	}
	merge(whole + "another size")
	if names, _ := archiveNames(dir); !slices.Equal(names, []string{"S V001.cbz", "S V002.cbz", "S V003.cbz"}) {
		t.Errorf("once repaired: %v", names)
	}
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

// Three volumes of three chapters, each beginning with a coloured cover.
func coverFixture(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	a, dir := testApp(t, root), filepath.Join(root, "S")
	page := pngPage(t, 100, 150, color.White)
	for n := range 9 {
		first := page
		if n%3 == 0 {
			first = pngPage(t, 100, 150, color.RGBA{200, uint8(20 * n), 30, 255})
		}
		writeCBZ(t, filepath.Join(dir, fmt.Sprintf("S - %04d.cbz", n+1)), map[string]string{"1.png": first, "2.png": page})
	}
	mustScan(t, a)
	return a, dir
}

func TestCoversSuggestVolumes(t *testing.T) {
	a, dir := coverFixture(t)
	c := newClient(t, a)
	if v := c.do("GET", "merge/covers", with("path", dir, "series", "S"), "", 200); fmt.Sprint(v["sizes"]) != "[3 3 3]" || fmt.Sprint(v["covers"]) != "[2 0 0 2 0 0 2 0 0]" {
		t.Errorf("%v", v)
	}
	a.update(func(s *Settings) { s.NightFrom, s.NightTo, s.NightCheck = 0, 0, false })
	if err := a.nightly(time.Now()); err != nil {
		t.Fatal(err)
	}
	startLanes(t, a, "night")
	j, _ := a.jobs(`kind = 'covers'`)
	if len(j) != 1 {
		t.Fatalf("%+v", j)
	}
	if r := waitJob(t, a, j[0].ID); r[0].state != "ok" || r[0].Changed != 3 {
		t.Errorf("%+v", r)
	}
	v := c.do("GET", "health", nil, "", 200)["issues"].(map[string]any)["merge"].(map[string]any)["rows"].([]any)[0].(map[string]any)
	if v["volumes"] != 3.0 || v["count"] != 9.0 || v["name"] != "S" {
		t.Errorf("%v", v)
	}
	// One more chapter and the suggestion is out of date.
	writeCBZ(t, filepath.Join(dir, "S - 0010.cbz"), map[string]string{"1.gif": gifPage})
	mustScan(t, a)
	if v := c.do("GET", "health", nil, "", 200)["issues"].(map[string]any)["merge"].(map[string]any)["rows"].([]any)[0].(map[string]any); v["volumes"] != nil {
		t.Errorf("%v", v)
	}
}

func TestMainSeries(t *testing.T) {
	names := []string{"B - 0001.cbz", "A - 0001.cbz", "Main - 0001.cbz"}
	if s := mainSeries(names, "/l/Main"); s != "Main" {
		t.Error(s)
	}
	if s := mainSeries(names, "/l/Other"); s != "A" {
		t.Error(s)
	}
	if s := mainSeries(nil, "/l/Other"); s != "Other" {
		t.Error(s)
	}
}

func TestMergeFailures(t *testing.T) {
	for want, spoil := range map[string]func(p string){
		"noimages":  func(p string) { writeCBZ(t, p, map[string]string{"x.txt": "x"}) },
		"truncated": func(p string) { os.WriteFile(p, []byte("PK"), 0o644) },
		"notfound":  func(p string) { os.Remove(p) },
	} {
		a, dir, plan := mergeFixture(t)
		p := filepath.Join(dir, "S - 0004.cbz")
		spoil(p)
		if st, err := os.Stat(p); err == nil {
			plan.Volumes[1].Etags[1] = etagOf(st)
		}
		startLanes(t, a)
		id, err := enqueueMerge(a, dir, plan, 1)
		if err != nil {
			t.Fatal(err)
		}
		items := waitJob(t, a, id)
		if items[1].state != "error" || items[1].Note != "S - 0004.cbz: "+want || items[0].Note != "undone" {
			t.Errorf("%s: %+v", want, items)
		}
		if n, high := volumesOf(func() []string { l, _ := archiveNames(dir); return l }(), "S"); n != 0 {
			t.Errorf("%s: %d volumes were left, up to %d", want, n, high)
		}
		if g, _ := a.trashGroups(); len(g) != 0 {
			t.Errorf("%s: %+v", want, g)
		}
	}
}

func TestInfoFromName(t *testing.T) {
	for name, want := range map[string]string{
		"A B V012.cbz":        "map[Number:12 PageCount:3 Series:A B Volume:12]",
		"A-B - 0010.cbz":      "map[Number:10 PageCount:3 Series:A-B]",
		"A - 0010_5.cbz":      "map[Number:10.5 PageCount:3 Series:A]",
		"A - 0010_5_2.cbz":    "map[Number:10.5.2 PageCount:3 Series:A]",
		"A - SP01.cbz":        "map[Number:SP01 PageCount:3 Series:A]",
		"Anything at all.cbz": "map[PageCount:3]",
	} {
		if got := fmt.Sprint(infoFromName(name, 3)); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestVolumeInfo(t *testing.T) {
	for want, v := range map[string]*ComicInfo{"4-9": volumeInfo("S", 2, 4, 9, 80), "2": volumeInfo("S", 2, 0, 0, 80)} { // only specials
		if f := v.Fields; f["Number"] != want || f["Volume"] != "2" || f["Title"] != "S Vol.2" || f["PageCount"] != "80" {
			t.Errorf("%s: %v", want, f)
		}
	}
}

func TestComicInfoEncodings(t *testing.T) {
	for name, src := range map[string]string{
		"utf-8":           "<?xml version=\"1.0\" encoding=\"UTF-8\"?><ComicInfo><Title>Perché</Title></ComicInfo>",
		"none":            "<ComicInfo><Title>Perché</Title></ComicInfo>",
		"latin-1":         "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><ComicInfo><Title>Perch\xe9</Title></ComicInfo>",
		"windows":         "<?xml version=\"1.0\" encoding=\"windows-1252\"?><ComicInfo><Title>Perch\xe9</Title></ComicInfo>",
		"claims utf-16":   "<?xml version=\"1.0\" encoding=\"utf-16\"?><ComicInfo><Title>Perché</Title></ComicInfo>",
		"byte order mark": "\ufeff<ComicInfo><Title>\n Perché </Title></ComicInfo>",
	} {
		if c, err := parseComicInfo([]byte(src)); err != nil || c.Fields["Title"] != "Perché" {
			t.Errorf("%s: %v %v", name, c, err)
		}
	}
	for _, src := range []string{"", "<ComicInfo>", "<ComicInfo><Title></ComicInfo>"} {
		if _, err := parseComicInfo([]byte(src)); !errors.Is(err, userError("badxml")) {
			t.Errorf("%q: %v", src, err)
		}
	}
}

func TestWriteInfoOptions(t *testing.T) {
	root := t.TempDir()
	a := testApp(t, root)
	startLanes(t, a)
	p := filepath.Join(root, "S", "S - 0007.cbz")
	run := func(info string, o Params) (string, item) {
		t.Helper()
		writeCBZ(t, p, map[string]string{"1.gif": gifPage, "ComicInfo.xml": info})
		r := runNow(t, a, "metadata", o, p)[0]
		ar, _ := openArchive(p)
		defer ar.Close()
		b, _ := ar.comicInfo().bytes()
		return string(b), r
	}
	title := map[string]string{"Title": "T"}
	if got, r := run("<oops", Params{Fields: title}); r.Note != "badxml" || got != "<oops" {
		t.Errorf("what cannot be read must stay: %+v", r)
	}
	if got, r := run("<oops", Params{Fields: title, Force: true}); r.state != "ok" || !strings.Contains(got, "<Title>T<") {
		t.Errorf("unless a new one is wanted: %+v %s", r, got)
	}
	if got, _ := run("<ComicInfo><Number>1</Number></ComicInfo>", Params{Fields: title, FromName: true}); !strings.Contains(got, "<Number>7<") || !strings.Contains(got, "<Title>T<") {
		t.Errorf("from the name: %s", got)
	}
	if _, r := run("<ComicInfo/>", Params{Fields: map[string]string{"Nonsense": "x"}}); r.Note != "badrequest" {
		t.Errorf("%+v", r)
	}
}
