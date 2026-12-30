package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nwaples/rardecode/v2"
)

const (
	comicInfoName = "ComicInfo.xml"
	maxEntry      = 512 << 20 // no page is larger than this
)

// entry is one file of an archive: read on demand from the source, or new data.
type entry struct {
	name string
	size int64
	zf   *zip.File // set when it can be copied without recompressing
	open func() (io.ReadCloser, error)
	data []byte
}

func (e entry) bytes() ([]byte, error) {
	if e.data != nil {
		return e.data, nil
	}
	r, err := e.open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxEntry+1))
	if err == nil && len(b) > maxEntry {
		err = errors.New("entry too large")
	}
	return b, err
}

// archive is an open CBZ or CBR. Entries keep the order they are stored in.
type archive struct {
	entries []entry
	closer  io.Closer
	rar     string // path, when it is a RAR
}

func (a *archive) Close() {
	if a.closer != nil {
		a.closer.Close()
	}
}

func isCBR(p string) bool { return strings.EqualFold(filepath.Ext(p), ".cbr") }

func openArchive(p string) (*archive, error) {
	a := &archive{}
	if isCBR(p) {
		files, err := rardecode.List(p)
		if err != nil {
			return nil, err
		}
		a.rar = p
		for i, f := range files {
			if f.IsDir {
				continue
			}
			open := f.Open
			if f.Solid {
				open = func() (io.ReadCloser, error) { return openSolid(p, i) }
			}
			a.entries = append(a.entries, entry{name: f.Name, size: f.UnPackedSize, open: open})
		}
		return a, nil
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, err
	}
	a.closer = z
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, "/") {
			a.entries = append(a.entries, entry{name: f.Name, size: int64(f.UncompressedSize64), zf: f, open: f.Open})
		}
	}
	return a, nil
}

func openRAR(p string) (*rardecode.ReadCloser, error) { return rardecode.OpenReader(p) }

// openSolid unpacks everything before file n, which solid archives require.
// ponytail: leafing through one costs a full pass per page; converting it to
// CBZ is the cure, a cache of the last archive would be the next step.
func openSolid(p string, n int) (io.ReadCloser, error) {
	r, err := openRAR(p)
	if err != nil {
		return nil, err
	}
	for range n + 1 {
		if _, err := r.Next(); err != nil {
			r.Close()
			return nil, err
		}
	}
	return r, nil
}

func ext(name string) string { return strings.ToLower(path.Ext(name)) }

func isImage(name string) bool {
	switch ext(name) {
	case ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".avif", ".tif", ".tiff":
		return !strings.HasPrefix(name, "__MACOSX/")
	}
	return false
}

// pages returns the images in reading order, which is the order of their names.
func (a *archive) pages() []entry {
	var out []entry
	for _, e := range a.entries {
		if isImage(e.name) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(x, y entry) int { return cmp.Compare(x.name, y.name) })
	return out
}

func (a *archive) comicInfo() *entry {
	for i, e := range a.entries {
		if strings.EqualFold(e.name, comicInfoName) {
			return &a.entries[i]
		}
	}
	return nil
}

// buildZip assembles an archive in memory and reads it back: every entry must
// decompress and match its checksum before the result may replace anything.
// Entries that come from another ZIP are copied as they are.
func buildZip(entries []entry) ([]byte, error) {
	var buf bytes.Buffer
	total := 0
	for _, e := range entries {
		total += int(e.size) + len(e.name)*2 + 256
	}
	buf.Grow(total)
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		if e.zf != nil && e.data == nil {
			h := e.zf.FileHeader
			h.Name, h.Extra, h.NonUTF8 = e.name, nil, false
			h.Flags |= 0x800 // names are UTF-8
			w, err := zw.CreateRaw(&h)
			if err != nil {
				return nil, err
			}
			r, err := e.zf.OpenRaw()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", e.name, err)
			}
			if _, err := io.Copy(w, r); err != nil {
				return nil, fmt.Errorf("%s: %w", e.name, err)
			}
			continue
		}
		b, err := e.bytes()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.name, err)
		}
		method := zip.Store // pages are compressed already
		if !isImage(e.name) || ext(e.name) == ".bmp" {
			method = zip.Deflate
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: method})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(b); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), verifyZip(buf.Bytes(), len(entries))
}

func verifyZip(data []byte, entries int) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if len(z.File) != entries {
		return fmt.Errorf("verification: %d entries instead of %d", len(z.File), entries)
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		_, err = io.Copy(io.Discard, r)
		r.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

func pageName(n, pad int, extension string) string {
	return fmt.Sprintf("page_%0*d%s", pad, n, extension)
}

// padFor is the width of page numbers: 3 digits, more for longer archives.
func padFor(pages int) int { return max(3, len(fmt.Sprint(pages))) }

// Problem is one damaged page, or the whole archive when Page is 0.
type Problem struct {
	Page  int    `json:"page"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

// Info is what the index knows about one archive.
type Info struct {
	Pages     int       `json:"pages"`
	WebP      int       `json:"webp"`
	ComicInfo bool      `json:"comicinfo"`
	Wide      int       `json:"wide"`
	Cover     int       `json:"cover"`
	Depth     string    `json:"depth"`
	Problems  []Problem `json:"problems"`
	etag      string
}

func etagOf(st fs.FileInfo) string { return makeEtag(st.ModTime().UnixNano(), st.Size()) }

func makeEtag(mtime, size int64) string { return fmt.Sprintf("%x-%x", mtime, size) }

type execer interface {
	Exec(string, ...any) (sql.Result, error)
}

func (a *App) saveInfo(p string, i *Info) error {
	js, err := json.Marshal(i.Problems)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT OR REPLACE INTO info VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p, filepath.Dir(p), i.etag, i.Pages, i.WebP, i.ComicInfo, i.Wide, i.Cover, i.Depth, string(js))
	return err
}

const infoColumns = `path, etag, pages, webp, comicinfo, wide, cover, depth, problems`

func scanInfo(row interface{ Scan(...any) error }) (p string, i *Info, err error) {
	i = &Info{}
	var js string
	if err = row.Scan(&p, &i.etag, &i.Pages, &i.WebP, &i.ComicInfo, &i.Wide, &i.Cover, &i.Depth, &js); err != nil {
		return "", nil, err
	}
	i.Problems, err = parseProblems(js)
	return p, i, err
}

func parseProblems(js string) (p []Problem, err error) {
	err = json.Unmarshal([]byte(js), &p)
	return p, err
}

// info returns what is known about an archive, reading its directory of
// entries when the file is new or changed.
func (a *App) info(p string, st fs.FileInfo) (*Info, error) {
	_, i, err := scanInfo(a.db.QueryRow(`SELECT `+infoColumns+` FROM info WHERE path = ? AND etag = ?`, p, etagOf(st)))
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return i, err
	}
	i = &Info{etag: etagOf(st), Wide: -1, Cover: -1, Problems: []Problem{}}
	ar, err := openArchive(p)
	if err != nil {
		if diskError(err) {
			return nil, err
		}
		i.Problems = append(i.Problems, Problem{Error: errText(err)})
		return i, a.saveInfo(p, i)
	}
	defer ar.Close()
	for _, e := range ar.pages() {
		i.Pages++
		if ext(e.name) == ".webp" {
			i.WebP++
		}
	}
	i.ComicInfo = ar.comicInfo() != nil
	if i.Pages == 0 {
		i.Problems = append(i.Problems, Problem{Error: "noimages"})
	}
	return i, a.saveInfo(p, i)
}

// diskError tells a disk or a share that does not answer from a damaged file:
// it says nothing about the file, so it must not be remembered as its problem.
func diskError(err error) bool {
	var disk *fs.PathError
	return errors.As(err, &disk)
}

// errText turns the common failures into codes the interface can translate.
func errText(err error) string {
	var unsupported jpeg.UnsupportedError
	switch {
	case errors.As(err, &unsupported):
		return "unsupported"
	case errors.Is(err, zip.ErrFormat), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return "truncated"
	case errors.Is(err, zip.ErrChecksum):
		return "checksum"
	}
	return err.Error()
}

// FileInfo is one archive in a folder.
type FileInfo struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Kind   Kind   `json:"kind"`
	Number int    `json:"number"`
	Size   int64  `json:"size"`
	Etag   string `json:"etag"`
	// Nobody has looked into it yet: Info says nothing.
	Pending bool     `json:"pending,omitempty"`
	Reading *Reading `json:"reading,omitempty"`
	*Info
}

type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// readFolder lists the archives and subfolders of dir and looks into the
// archives it has not seen before, which takes seconds on a network share: with
// quick those are only marked as pending.
func (a *App) readFolder(dir string, quick bool) (files []FileInfo, dirs []Folder, err error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	known := map[string]*Info{}
	rows, err := a.db.Query(`SELECT `+infoColumns+` FROM info WHERE dir = ?`, dir)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		p, i, err := scanInfo(rows)
		if err != nil {
			return nil, nil, err
		}
		known[p] = i
	}
	files, dirs = []FileInfo{}, []Folder{}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 16)
	stats := make([]fs.FileInfo, len(list))
	for n, e := range list {
		p := filepath.Join(dir, e.Name())
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, Folder{e.Name(), p})
			continue
		}
		if !isArchive(e.Name()) {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				if i := known[p]; !quick && (i == nil || i.etag != etagOf(st)) {
					a.info(p, st)
				}
				stats[n] = st
			}
		})
	}
	wg.Wait()
	var names []string
	for _, e := range list {
		if isArchive(e.Name()) {
			names = append(names, e.Name())
		}
	}
	read, err := a.readings(dir)
	if err != nil {
		return nil, nil, err
	}
	numbered := titledFiles(names)
	for n, st := range stats {
		if st == nil {
			continue
		}
		p := filepath.Join(dir, list[n].Name())
		i := known[p]
		pending := false
		if i == nil || i.etag != etagOf(st) {
			if quick {
				i, pending = &Info{Wide: -1, Cover: -1, Problems: []Problem{}}, true
			} else if i, err = a.info(p, st); err != nil {
				i = &Info{Wide: -1, Cover: -1, Problems: []Problem{{Error: errText(err)}}}
			}
		}
		kind, number := classify(list[n].Name())
		if t, ok := numbered[list[n].Name()]; ok && (kind == Special || kind == Other) {
			kind = Titled
			number, _ = strconv.Atoi(t.number)
		}
		files = append(files, FileInfo{list[n].Name(), p, kind, number, st.Size(), etagOf(st), pending, read[p], i})
	}
	return files, dirs, nil
}
