package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What the user does not want to hear about again, by kind of issue.
const healthSchema = `
CREATE TABLE IF NOT EXISTS ignored (issue TEXT NOT NULL, path TEXT NOT NULL, PRIMARY KEY (issue, path)) WITHOUT ROWID;`

// Issue is one thing that could be better, with the file or series it concerns.
type Issue struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Problems []Problem `json:"problems,omitempty"`
	Count    int       `json:"count,omitempty"`
	Volumes  int       `json:"volumes,omitempty"` // recognised by their covers
	Gaps     []gap     `json:"gaps,omitempty"`
	Files    []copyOf  `json:"files,omitempty"` // that seem to be the same
}

// gap is what is missing between the first and the last number of a series.
type gap struct {
	Kind    Kind   `json:"kind"`
	Count   int    `json:"count"`
	Numbers string `json:"numbers"` // "3-5, 8"
}

type copyOf struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type issues struct {
	Count int     `json:"count"`
	Rows  []Issue `json:"rows"` // the first ones

	Ignored []Issue `json:"ignored,omitempty"`
}

const maxIssues = 500 // shown at once

// findGaps lists the series that lack some numbers.
func (a *App) findGaps() ([]Issue, error) {
	rows, err := a.db.Query(`SELECT DISTINCT series, kind, number FROM files WHERE kind IN ('chapter', 'volume') ORDER BY series, kind, number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Issue
	var series, of string
	var kind, last Kind
	var before, n int
	var ranges []string
	missing := 0
	flush := func() {
		if missing == 0 {
			return
		}
		if len(ranges) > 12 {
			ranges = append(ranges[:12], "…")
		}
		if len(out) == 0 || out[len(out)-1].Path != of {
			out = append(out, Issue{Path: of, Name: filepath.Base(of)})
		}
		i := &out[len(out)-1]
		i.Gaps = append(i.Gaps, gap{last, missing, strings.Join(ranges, ", ")})
		i.Count += missing
		missing, ranges = 0, nil
	}
	for rows.Next() {
		if err := rows.Scan(&series, &kind, &n); err != nil {
			return nil, err
		}
		if series != of || kind != last {
			flush()
			of, last = series, kind
		} else if n == before+2 {
			missing++
			ranges = append(ranges, fmt.Sprint(before+1))
		} else if n > before+2 {
			missing += n - before - 1
			ranges = append(ranges, fmt.Sprintf("%d-%d", before+1, n-1))
		}
		before = n
	}
	flush()
	return out, rows.Err()
}

var leadingZeros = regexp.MustCompile(`(^|\D)0+(\d)`)

// sameName is what the names of one chapter have in common, however they are
// written: "S - 0010_0005.cbz" and "S - 010_5.cbr".
func sameName(name string) string {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	return strings.ToLower(leadingZeros.ReplaceAllString(name, "$1$2"))
}

// findCopies lists the files of a series that seem to be the same: the same
// chapter twice, or two files as large as each other to the byte.
func (a *App) findCopies() ([]Issue, error) {
	rows, err := a.db.Query(`SELECT series, path, size FROM files WHERE kind <> 'backup' AND size > 0 ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := map[string][]copyOf{}
	for rows.Next() {
		var series string
		var c copyOf
		if err := rows.Scan(&series, &c.Path, &c.Size); err != nil {
			return nil, err
		}
		c.Name = filepath.Base(c.Path)
		for _, key := range []string{"name " + sameName(c.Name), fmt.Sprint("size ", c.Size)} {
			key = series + "\x00" + key
			groups[key] = append(groups[key], c)
		}
	}
	var out []Issue
	for _, files := range groups {
		if len(files) > 1 {
			out = append(out, Issue{Path: files[0].Path, Name: filepath.Base(filepath.Dir(files[0].Path)), Files: files})
		}
	}
	slices.SortFunc(out, func(a, b Issue) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(len(b.Files), len(a.Files)))
	})
	// The same files may share both the name and the size.
	out = slices.CompactFunc(out, func(a, b Issue) bool { return a.Path == b.Path })
	return out, rows.Err()
}

// sift parts what was found from what the user chose to ignore.
func (a *App) sift(kind string, found []Issue) (l issues, err error) {
	rows, err := a.db.Query(`SELECT path FROM ignored WHERE issue = ?`, kind)
	if err != nil {
		return l, err
	}
	defer rows.Close()
	ignored := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return l, err
		}
		ignored[p] = true
	}
	l.Rows = []Issue{}
	for _, i := range found {
		if ignored[i.Path] {
			l.Ignored = append(l.Ignored, i)
			continue
		}
		l.Count++
		if len(l.Rows) < maxIssues {
			l.Rows = append(l.Rows, i)
		}
	}
	return l, rows.Err()
}

func (a *App) ignore(issue, path string, on bool) error {
	q := `DELETE FROM ignored WHERE issue = ? AND path = ?`
	if on {
		q = `INSERT OR IGNORE INTO ignored VALUES (?, ?)`
	}
	_, err := a.db.Exec(q, issue, path)
	return err
}

// health sums up what the index knows. It reads nothing from the disk.
func (a *App) health() (any, error) {
	lists := map[string]string{
		"damaged": `SELECT files.path, problems, 0, 0 FROM files JOIN info USING (path) WHERE problems <> '[]' ORDER BY files.path`,
		"backup":  `SELECT path, '[]', 0, 0 FROM files WHERE kind = 'backup' ORDER BY path`,
		"names":   `SELECT path, '[]', 0, 0 FROM files WHERE kind = 'other' ORDER BY path`,
		"cbr":     `SELECT path, '[]', 0, 0 FROM files WHERE lower(path) LIKE '%.cbr' ORDER BY path`,
		"wide":    `SELECT files.path, '[]', 0, 0 FROM files JOIN info USING (path) WHERE wide = 1 AND kind = 'volume' ORDER BY files.path`,
		"merge": `SELECT m.series, '[]', n, ifnull(json_array_length(sizes), 0)
			FROM (SELECT series, SUM(kind = 'chapter') AS n FROM files GROUP BY series) m
			LEFT JOIN suggestions s ON s.series = m.series AND s.chapters = n
			WHERE n >= ` + "(SELECT ifnull(json_extract((SELECT value FROM meta WHERE key = 'settings'), '$.perVolume'), 7))" + ` ORDER BY n DESC`,
	}
	out := map[string]issues{}
	for name, q := range lists {
		var l issues
		if err := a.db.QueryRow(`SELECT COUNT(*) FROM (` + q + `)`).Scan(&l.Count); err != nil {
			return nil, err
		}
		rows, err := a.db.Query(q+` LIMIT ?`, maxIssues)
		if err != nil {
			return nil, err
		}
		l.Rows = []Issue{}
		for rows.Next() {
			var i Issue
			var js string
			if err := rows.Scan(&i.Path, &js, &i.Count, &i.Volumes); err != nil {
				rows.Close()
				return nil, err
			}
			if i.Problems, err = parseProblems(js); err != nil {
				rows.Close()
				return nil, err
			}
			i.Name = filepath.Base(i.Path)
			l.Rows = append(l.Rows, i)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out[name] = l
	}
	for kind, find := range map[string]func() ([]Issue, error){"gaps": a.findGaps, "copies": a.findCopies} {
		found, err := find()
		if err != nil {
			return nil, err
		}
		if out[kind], err = a.sift(kind, found); err != nil {
			return nil, err
		}
	}
	var total, quick, deep int
	err := a.db.QueryRow(`SELECT COUNT(*), ifnull(SUM(depth = 'quick'), 0), ifnull(SUM(depth = 'deep'), 0)
		FROM files LEFT JOIN info USING (path)`).Scan(&total, &quick, &deep)
	if err != nil {
		return nil, err
	}
	night, err := a.nightCheck(time.Now(), total-deep)
	return map[string]any{"night": night, "total": total, "quick": quick, "deep": deep, "issues": out,
		"libraries": a.Settings().Libraries, "sep": string(filepath.Separator)}, err
}
