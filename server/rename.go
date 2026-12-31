package main

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Looser than the rules of names.go: these read what the standard names are
// made from.
var (
	anyVolumeRE  = regexp.MustCompile(`(?i)^.+?[ _-]+v(?:ol(?:ume)?)?[. ]*(\d+)$`)
	anyChapterRE = regexp.MustCompile(`(?i)^(?:(?:chapter|chap|ch|capitolo|cap|episode|episodio|ep)[. ]*|#)?(\d+(?:[._]\d+)*)_?$`)
	anySpecialRE = regexp.MustCompile(`(?i)^sp(?:ecial[ei]?)?[. ]*(\d+)$`)
	wholeRE      = regexp.MustCompile(`^(\d+)(?:_(?:19|20)\d\d)?$`) // "0039_2022" is number 39 of 2022
	anyTitleRE   = regexp.MustCompile(`^(\d+)(?:_? +|-)(\S.*)$`)    // "0254 Vite in gioco", "0001-EPISODE0001"
)

// Naming is what a file would be called. Note is a code: why it keeps its name.
type Naming struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// planNames gives the files, all of one folder, their standard names:
// "Series V001", "Series - 0001", "Series - 0001 - Title" and "Series - SP01".
// With p.Volumes a chapter gets the name of the volume with its number.
func planNames(files []string, p Params) ([]Naming, error) {
	if len(files) == 0 {
		return nil, userError("nofiles")
	}
	dir := filepath.Dir(files[0])
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	taken := map[string]int{} // in lower case, as shares often ignore it
	for _, e := range list {
		taken[strings.ToLower(e.Name())]++
		if isArchive(e.Name()) {
			names = append(names, e.Name())
		}
	}
	series := strings.TrimSpace(p.Series)
	if series == "" {
		series = filepath.Base(dir)
	}
	if err := checkName(series + " V001.cbz"); err != nil {
		return nil, err
	}
	numbered, main := titledFiles(names), mainSeries(names, dir)
	out := make([]Naming, len(files))
	for i, f := range files {
		if filepath.Dir(f) != dir {
			return nil, userError("badrequest")
		}
		old := filepath.Base(f)
		out[i] = Naming{Path: f, Name: old, Note: "unknown"}
		base := strings.TrimSuffix(old, filepath.Ext(old))
		part := ""
		if t, ok := numbered[old]; ok {
			part = chapterPart(t.number, t.title, p.Titles && !p.Volumes)
		} else if k, _ := classify(old); k != Backup {
			part = standardPart(base, main, p.Titles && !p.Volumes)
		}
		if number, ok := strings.CutPrefix(part, " - "); ok && p.Volumes {
			part = "" // "0010_5" and "SP01" are no volumes
			if m := wholeRE.FindStringSubmatch(number); m != nil {
				part = " V" + pad(m[1], 3)
			}
		}
		if part == "" {
			continue
		}
		name := series + part + filepath.Ext(old)
		if name == old {
			out[i].Note = "same"
			continue
		}
		out[i].Name, out[i].Note = name, ""
		if !strings.EqualFold(name, old) {
			taken[strings.ToLower(name)]++
		}
	}
	for i, n := range out { // two files must not want one name
		if n.Note == "" && taken[strings.ToLower(n.Name)] > 1 {
			out[i].Note = "conflict"
		}
	}
	return out, nil
}

// standardPart is what follows the series in the standard name, or "" when the
// name does not say what the file is.
func standardPart(base, main string, titles bool) string {
	if m := anyVolumeRE.FindStringSubmatch(base); m != nil {
		return " V" + pad(m[1], 3)
	}
	i := strings.LastIndex(base, " -")
	if i < 0 {
		return ""
	}
	tag := strings.TrimSpace(base[i+2:])
	if m := anyChapterRE.FindStringSubmatch(tag); m != nil {
		return chapterPart(m[1], "", titles)
	}
	if m := anySpecialRE.FindStringSubmatch(tag); m != nil {
		return " - SP" + pad(m[1], 2)
	}
	if m := anyTitleRE.FindStringSubmatch(tag); m != nil {
		return chapterPart(m[1], m[2], titles)
	}
	if specialRE.MatchString(tag) && strings.TrimSpace(base[:i]) == main { // "Series - Prologue"
		return " - " + tag
	}
	return ""
}

func chapterPart(number, title string, titles bool) string {
	first, rest, more := strings.Cut(strings.ReplaceAll(number, ".", "_"), "_")
	s := " - " + pad(first, 4)
	if more {
		s += "_" + rest
	}
	if titles && title != "" && title != number {
		s += " - " + title
	}
	return s
}

func pad(digits string, width int) string {
	digits = strings.TrimLeft(digits, "0")
	return strings.Repeat("0", max(0, width-len(digits))) + digits
}

func (a *App) previewNames(r *http.Request) (any, error) {
	in, err := readJSON[struct {
		Paths  []string
		Params Params
	}](r)
	if err != nil {
		return nil, err
	}
	files, err := a.expand(in.Paths, isArchive, "1")
	if err != nil {
		return nil, err
	}
	return planNames(files, in.Params)
}

// addRename queues only the files whose names change. The names are settled
// now: once some files are renamed, the folder no longer tells the same.
func (a *App) addRename(files []string, p Params) (int64, error) {
	plan, err := planNames(files, p)
	if err != nil {
		return 0, err
	}
	files, p.Names = nil, nil
	for _, n := range plan {
		if n.Note == "" {
			files, p.Names = append(files, n.Path), append(p.Names, n.Name)
		}
	}
	if len(files) == 0 {
		return 0, userError("nofiles")
	}
	return a.enqueue("rename", "", labelOf(files), files, p)
}

func renameFile(t *task, p string) (Result, error) {
	if t.n >= len(t.Names) {
		return Result{}, userError("badrequest")
	}
	target := filepath.Join(filepath.Dir(p), t.Names[t.n])
	if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(target); err == nil { // done just before a crash
			return Result{Output: target}, nil
		}
	}
	_, err := t.rename(p, t.Names[t.n])
	if err != nil {
		return Result{}, err
	}
	return Result{Output: target}, nil
}

// undoRename queues a job that gives the files of another their old names.
func (a *App) undoRename(id int64) error {
	jobs, err := a.jobs(`id = ? AND kind = 'rename' AND state IN ('done', 'cancelled')`, id)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		return fs.ErrNotExist
	}
	items, err := a.items(`job = ? AND state = 'ok' ORDER BY n`, id)
	if err != nil {
		return err
	}
	var files, names []string
	for _, i := range items {
		files, names = append(files, i.Output), append(names, filepath.Base(i.path))
	}
	if len(files) == 0 {
		return userError("nofiles")
	}
	_, err = a.enqueue("rename", "", jobs[0].Label, files, Params{Names: names})
	return err
}
