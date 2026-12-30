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
