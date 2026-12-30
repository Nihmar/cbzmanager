package main

import (
	"encoding/json"
	"log"
	"path/filepath"
	"slices"
	"time"
)

// Night work reads and suggests; it never changes a file.
const nightSchema = `
-- Volumes recognised by their covers; valid while the series has that many chapters.
DROP TABLE IF EXISTS suggestions; -- found by an older rule
CREATE TABLE IF NOT EXISTS suggested (series TEXT PRIMARY KEY, chapters INTEGER NOT NULL, sizes TEXT NOT NULL);
-- How many files each night managed to check.
CREATE TABLE IF NOT EXISTS nights (day TEXT PRIMARY KEY, checked INTEGER NOT NULL) WITHOUT ROWID;`

// night reports whether now is in the hours for unattended work.
func (s Settings) night(now time.Time) bool {
	h := now.Hour()
	if s.NightFrom > s.NightTo {
		return h >= s.NightFrom || h < s.NightTo
	}
	return s.NightFrom == s.NightTo || h >= s.NightFrom && h < s.NightTo
}

// nightOf names a night: the same before and after midnight.
func nightOf(now time.Time) string { return now.Add(-12 * time.Hour).Format(time.DateOnly) }

func (a *App) countNight(now time.Time) {
	if _, err := a.db.Exec(`INSERT INTO nights VALUES (?, 1) ON CONFLICT DO UPDATE SET checked = checked + 1`, nightOf(now)); err != nil {
		log.Print(err)
	}
}

// NightCheck says how the complete check of the library is going.
type NightCheck struct {
	On     bool `json:"on"`
	From   int  `json:"from"`
	Last   int  `json:"last"`   // files checked in the last finished night
	Nights int  `json:"nights"` // still needed at that pace; 0: nobody knows yet
}

func (a *App) nightCheck(now time.Time, left int) (n NightCheck, err error) {
	s := a.Settings()
	n = NightCheck{On: s.NightCheck, From: s.NightFrom}
	current := ""
	if s.night(now) {
		current = nightOf(now) // not over: it would look slower than it is
	}
	var some, sum int
	err = a.db.QueryRow(`SELECT COUNT(*), ifnull(SUM(checked), 0), ifnull(MAX(CASE nr WHEN 1 THEN checked END), 0) FROM
		(SELECT checked, ROW_NUMBER() OVER (ORDER BY day DESC) nr FROM nights WHERE day <> ?) WHERE nr <= 7`, current).Scan(&some, &sum, &n.Last)
	if sum > 0 {
		n.Nights = (left*some + sum - 1) / sum
	}
	return n, err
}

// nightly queues the analysis of the night, once per night. What is not done
// by the morning waits for the next one.
func (a *App) nightly(now time.Time) error {
	s := a.Settings()
	if !s.NightCheck && !s.NightCovers || !a.nightTime(now) {
		return nil
	}
	night := nightOf(now)
	var skip bool
	err := a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM meta WHERE key = 'night' AND value = ?)
		OR EXISTS (SELECT 1 FROM jobs WHERE lane = 'night' AND state NOT IN ('done', 'cancelled'))`, night).Scan(&skip)
	if err != nil || skip {
		return err
	}
	if s.NightCovers {
		if _, err := a.queueCovers("night"); err != nil {
			return err
		}
	}
	if s.NightCheck {
		if _, err := a.queueFound("validate", "night", `SELECT files.path FROM files LEFT JOIN info USING (path) WHERE ifnull(depth, '') <> 'deep'
			ORDER BY series, kind DESC, number, files.path`, Params{Deep: true}); err != nil {
			return err
		}
	}
	_, err = a.db.Exec(`INSERT OR REPLACE INTO meta VALUES ('night', ?)`, night)
	return err
}

// queueCovers queues the search for covers in the series nobody looked at since
// their chapters changed, and returns how many they are.
// ponytail: the number of chapters stands for their contents
func (a *App) queueCovers(lane string) (int, error) {
	return a.queueFound("covers", lane, `SELECT series FROM files GROUP BY series HAVING SUM(kind = 'chapter') >= ?
		AND SUM(kind = 'chapter') <> ifnull((SELECT chapters FROM suggested s WHERE s.series = files.series), -1)
		ORDER BY series`, Params{}, a.Settings().PerVolume)
}

// queueFound queues a job for the paths a query finds, if there are any.
func (a *App) queueFound(kind, lane, query string, p Params, args ...any) (int, error) {
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var items []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return 0, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil || len(items) == 0 {
		return 0, err
	}
	rows.Close()
	_, err = a.enqueue(kind, lane, labelOf(items), items, p)
	return len(items), err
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
	if _, err := t.db.Exec(`INSERT OR REPLACE INTO suggested VALUES (?, ?, ?)`, dir, known, string(js)); err != nil {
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
