package main

import (
	"path/filepath"
)

// Issue is one thing that could be better, with the file or series it concerns.
type Issue struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Problems []Problem `json:"problems,omitempty"`
	Count    int       `json:"count,omitempty"`
	Volumes  int       `json:"volumes,omitempty"` // recognised by their covers
}

type issues struct {
	Count int     `json:"count"`
	Rows  []Issue `json:"rows"` // the first ones
}

// health sums up what the index knows. It reads nothing from the disk.
func (a *App) health() (any, error) {
	const limit = 500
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
		rows, err := a.db.Query(q+` LIMIT ?`, limit)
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
	var total, quick, deep int
	err := a.db.QueryRow(`SELECT COUNT(*), ifnull(SUM(depth = 'quick'), 0), ifnull(SUM(depth = 'deep'), 0)
		FROM files LEFT JOIN info USING (path)`).Scan(&total, &quick, &deep)
	return map[string]any{"total": total, "quick": quick, "deep": deep, "issues": out,
		"libraries": a.Settings().Libraries, "sep": string(filepath.Separator)}, err
}
