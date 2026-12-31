package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Whole folders of a library: a new name, or the trash. A folder moves as it
// is, with whatever else it holds, in one step.

// under selects the rows whose path (column c) is ?1 or lies in it.
func under(c string) string {
	return `(` + c + ` = ?1 OR substr(` + c + `, 1, length(?1) + 1) = ?1 || '` + string(filepath.Separator) + `')`
}

// checkFolder refuses everything but the folders in a library, and those that
// something is working on.
func (a *App) checkFolder(p string) error {
	st, err := os.Lstat(p)
	if err != nil {
		return err
	}
	libraries := a.Settings().Libraries
	if !st.IsDir() || !slices.ContainsFunc(libraries, func(l string) bool { return inside(l, p) }) ||
		slices.ContainsFunc(append(libraries, a.dataDir), func(l string) bool { return inside(p, l) }) {
		return errForbidden
	}
	// Reading only finds the files gone; anything else would write in the old place.
	var busy bool
	err = a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM job_items i JOIN jobs j ON j.id = i.job
		WHERE j.state IN ('queued', 'running', 'finishing', 'paused') AND j.kind NOT IN ('validate', 'covers', 'signs') AND `+under("i.path")+`)`, p).Scan(&busy)
	if err == nil && busy {
		err = userError("busy")
	}
	return err
}

func (a *App) renameFolder(p, name string) (string, error) {
	if badName(name) || strings.TrimSpace(name) != name || name == "" {
		return "", userError("badname")
	}
	defer a.lock(p)()
	if err := a.checkFolder(p); err != nil {
		return "", err
	}
	target := filepath.Join(filepath.Dir(p), name)
	if target == p {
		return p, nil
	}
	if to, err := os.Lstat(target); err == nil {
		// On a case-insensitive share only the case may be changing.
		if from, err := os.Lstat(p); err != nil || !os.SameFile(from, to) {
			return "", fs.ErrExist
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// Everything known goes along, and what is in the trash returns to the new place.
	for _, c := range [][2]string{
		{"files", "path"}, {"files", "series"}, {"info", "path"}, {"info", "dir"}, {"thumbs", "path"}, {"signs", "path"},
		{"edits", "path"}, {"pictures", "path"}, {"reading", "path"}, {"ignored", "path"},
		{"directions", "series"}, {"suggested", "series"}, {"copies", "series"}, {"job_items", "path"}, {"trash", "path"}, {"trash", "stored"},
	} {
		if _, err := tx.Exec(`UPDATE OR REPLACE `+c[0]+` SET `+c[1]+` = ?2 || substr(`+c[1]+`, length(?1) + 1) WHERE `+under(c[1]), p, target); err != nil {
			return "", err
		}
	}
	// Undoing a merge or a renaming takes the paths in the plan and the results.
	quoted := func(s string) string {
		js, _ := json.Marshal(s + string(filepath.Separator))
		return strings.TrimSuffix(string(js), `"`)
	}
	for _, q := range []string{
		`UPDATE jobs SET params = replace(params, ?1, ?2) WHERE instr(params, ?1)`,
		`UPDATE job_items SET result = replace(result, ?1, ?2) WHERE instr(result, ?1)`,
	} {
		if _, err := tx.Exec(q, quoted(p), quoted(target)); err != nil {
			return "", err
		}
	}
	if err := move(p, target); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		move(target, p)
		return "", err
	}
	a.changes.Add(1)
	return target, nil
}

// discardFolder moves a folder to the trash, where it is one thing.
func (a *App) discardFolder(p string) error {
	defer a.lock(p)()
	if err := a.checkFolder(p); err != nil {
		return err
	}
	// Where another disk is mounted in the library, a series may hold a trash.
	var holds bool
	if err := a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM trash WHERE `+under("stored")+`)`, p).Scan(&holds); err != nil {
		return err
	} else if holds {
		return userError("holdstrash")
	}
	var size int64
	err := filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		st, err := d.Info()
		if err == nil {
			size += st.Size()
		}
		return err
	})
	if err != nil {
		return err
	}
	id, _, err := a.stash(newBatch(), "folder", p, size, "")
	if err != nil {
		return err
	}
	a.settle(id, false)
	for _, table := range []string{"files", "info", "thumbs", "signs"} {
		if _, err := a.db.Exec(`DELETE FROM `+table+` WHERE `+under("path"), p); err != nil {
			return err
		}
	}
	a.changes.Add(1)
	return nil
}
