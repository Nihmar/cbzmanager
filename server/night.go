package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"time"
)

// Night work reads and suggests; it never changes a file.
const nightSchema = `
-- Volumes recognised by their covers; valid while the series has that many chapters.
CREATE TABLE IF NOT EXISTS suggestions (series TEXT PRIMARY KEY, chapters INTEGER NOT NULL, sizes TEXT NOT NULL);`

// nightly queues the analysis of the night, once per night. What is not done
// by the morning waits for the next one.
func (a *App) nightly(now time.Time) error {
	s := a.Settings()
	if !s.NightCheck && !s.NightCovers || !a.nightTime(now) {
		return nil
	}
	night := now.Add(-12 * time.Hour).Format(time.DateOnly) // the same before and after midnight
	var skip bool
	err := a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM meta WHERE key = 'night' AND value = ?)
		OR EXISTS (SELECT 1 FROM jobs WHERE lane = 'night' AND state NOT IN ('done', 'cancelled'))`, night).Scan(&skip)
	if err != nil || skip {
		return err
	}
	queue := func(kind, query string, p Params, args ...any) error {
		rows, err := a.db.Query(query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		var items []string
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				return err
			}
			items = append(items, p)
		}
		if err := rows.Err(); err != nil || len(items) == 0 {
			return err
		}
		rows.Close()
		_, err = a.enqueue(kind, "night", labelOf(items), items, p)
		return err
	}
	if s.NightCovers {
		// ponytail: the number of chapters stands for their contents
		if err := queue("covers", `SELECT series FROM files GROUP BY series HAVING SUM(kind = 'chapter') >= ?
			AND SUM(kind = 'chapter') <> ifnull((SELECT chapters FROM suggestions s WHERE s.series = files.series), -1)
			ORDER BY series`, Params{}, s.PerVolume); err != nil {
			return err
		}
	}
	if s.NightCheck {
		if err := queue("validate", `SELECT files.path FROM files LEFT JOIN info USING (path) WHERE ifnull(depth, '') <> 'deep'
			ORDER BY series, kind DESC, number, files.path`, Params{Deep: true}); err != nil {
			return err
		}
	}
	_, err = a.db.Exec(`INSERT OR REPLACE INTO meta VALUES ('night', ?)`, night)
	return err
}

// findCovers looks for the covers of volumes among the chapters of a series.
func findCovers(t *task, dir string) (Result, error) {
	names, err := archiveNames(dir)
	if err != nil {
		return Result{}, err
	}
	chapters := collectChapters(names, mainSeries(names, dir))
	// Counted as nightly and health do, which includes the subfolders.
	var known int
	if err := t.db.QueryRow(`SELECT COUNT(*) FROM files WHERE series = ? AND kind = 'chapter'`, dir).Scan(&known); err != nil {
		return Result{}, err
	}
	sizes := suggest(t.covers(t.ctx, dir, chapters))
	if t.ctx.Err() != nil {
		return Result{}, t.ctx.Err()
	}
	js, _ := json.Marshal(sizes)
	if _, err := t.db.Exec(`INSERT OR REPLACE INTO suggestions VALUES (?, ?, ?)`, dir, known, string(js)); err != nil {
		return Result{}, err
	}
	if sizes == nil {
		return Result{Note: "nocovers"}, errSkipped
	}
	return Result{Changed: len(sizes)}, nil
}

// mainSeries is the series shown first for a folder: the one it is named after.
func mainSeries(names []string, dir string) string {
	all := mergeSeries(names)
	if len(all) == 0 || slices.Contains(all, filepath.Base(dir)) {
		return filepath.Base(dir)
	}
	return all[0]
}
