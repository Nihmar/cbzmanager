package main

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Kind says what a file is, judged by its name alone. The rules mirror
// IsVolumeFile/IsChapterFile in src/uservicemerge.pas.
type Kind string

const (
	Volume  Kind = "volume"  // "Series V001.cbz"
	Chapter Kind = "chapter" // "Series - 0010.cbz", "Series - 0010_15.cbz"
	Special Kind = "special" // "Series - SP01.cbz"
	Backup  Kind = "backup"  // "..._OLD.cbz"
	Other   Kind = "other"
	Titled  Kind = "titled" // "Tex 016 - Il fuoco!.cbz": only its folder can tell, see titledFiles
)

var (
	volumeRE  = regexp.MustCompile(`^.+ V(\d+)$`)
	chapterRE = regexp.MustCompile(`^(\d+)(_\d+)*$`)
	specialRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(_\d+)*$`)
)

func isArchive(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".cbz" || ext == ".cbr"
}

func classify(name string) (Kind, int) {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if strings.HasSuffix(base, "_OLD") {
		return Backup, 0
	}
	if m := volumeRE.FindStringSubmatch(base); m != nil {
		n, _ := strconv.Atoi(m[1])
		return Volume, n
	}
	// The rightmost " -" splits the series from the tag, so series names that
	// contain hyphens work.
	i := strings.LastIndex(base, " -")
	if i < 0 || strings.TrimSpace(base[:i]) == "" {
		return Other, 0
	}
	tag := strings.TrimSpace(base[i+2:])
	if m := chapterRE.FindStringSubmatch(tag); m != nil {
		n, _ := strconv.Atoi(m[1])
		return Chapter, n
	}
	if specialRE.MatchString(tag) {
		return Special, 0
	}
	return Other, 0
}

// numberTitle is a number followed by a title, where the name of a series ends.
type numberTitle struct{ number, title string }

var titledRE = regexp.MustCompile(`^(.+? )(\d+)_? +(?:- *)?(\S.*)$`)

// titledFiles finds the files named by number and title. One name is not enough:
// "Tex 100 - Ranger" is one and "Mob Psycho 100 - Extra" is not, so most of
// the files with the same beginning must have a number of their own.
func titledFiles(names []string) map[string]numberTitle {
	numbers, files := map[string]map[string]bool{}, map[string]int{}
	found, start := map[string]numberTitle{}, map[string]string{}
	for _, name := range names {
		if k, _ := classify(name); k == Volume || k == Backup {
			continue
		}
		m := titledRE.FindStringSubmatch(strings.TrimSuffix(name, filepath.Ext(name)))
		if m == nil {
			continue
		}
		if numbers[m[1]] == nil {
			numbers[m[1]] = map[string]bool{}
		}
		numbers[m[1]][m[2]] = true
		files[m[1]]++
		found[name], start[name] = numberTitle{m[2], m[3]}, m[1]
	}
	for name, s := range start {
		if n := len(numbers[s]); n < 2 || n*2 <= files[s] {
			delete(found, name)
		}
	}
	return found
}
