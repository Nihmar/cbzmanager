package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/gen2brain/webp"
)

// source is an archive opened for an operation.
type source struct {
	*archive
	path, etag string
	size       int64
}

func openSource(p string) (*source, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	ar, err := openArchive(p)
	if err != nil {
		return nil, err
	}
	return &source{ar, p, etagOf(st), st.Size()}, nil
}

// rewrite builds the new contents and swaps them in.
func (t *task) rewrite(reason string, s *source, entries []entry) (after int64, err error) {
	data, err := buildZip(entries)
	s.Close() // some systems cannot rename an open file
	if err != nil {
		return 0, err
	}
	if t.ctx.Err() != nil {
		return 0, t.ctx.Err()
	}
	return int64(len(data)), t.replace(t.job, reason, s.path, s.etag, data, t.Permanent)
}

// validate reads every entry and checks that the pages are images. A quick
// check looks at checksums and headers, a deep one decodes every page.
func validate(t *task, p string) (Result, error) {
	st, err := os.Stat(p)
	if err != nil {
		return Result{}, err
	}
	info, err := t.info(p, st)
	if err != nil {
		return Result{}, err
	}
	res := Result{Pages: info.Pages, Problems: info.Problems, Before: st.Size()}
	depth := "quick"
	if t.Deep {
		depth = "deep"
	}
	if !t.Force && (info.Depth == "deep" || info.Depth == depth) {
		res.Note = "checked"
		return res, errSkipped
	}
	bad, err := t.inspect(p)
	if err != nil {
		return res, err
	}
	res.Problems = bad
	// Only these two: the check takes a while, and looking at the file in the
	// meantime may have filled in the rest.
	js, _ := json.Marshal(bad)
	_, err = t.db.Exec(`UPDATE info SET problems = ?, depth = ? WHERE path = ? AND etag = ?`, string(js), depth, p, info.etag)
	return res, err
}

func (t *task) inspect(p string) ([]Problem, error) {
	bad := []Problem{}
	ar, err := openArchive(p)
	if err != nil {
		if diskError(err) {
			return nil, err
		}
		return append(bad, Problem{Error: errText(err)}), nil
	}
	defer ar.Close()
	if isCBR(p) {
		if err := ar.load(); diskError(err) {
			return nil, err
		} else if err != nil {
			return append(bad, Problem{Error: errText(err)}), nil
		}
	}
	pages := ar.pages()
	if len(pages) == 0 {
		return append(bad, Problem{Error: "noimages"}), nil
	}
	for _, e := range ar.entries { // the rest only has to be readable
		if !isImage(e.name) {
			if _, err := e.bytes(); diskError(err) {
				return nil, err
			} else if err != nil {
				bad = append(bad, Problem{Name: e.name, Error: errText(err)})
			}
		}
	}
	errs := make([]error, len(pages))
	err = t.each(len(pages), func(i int) error {
		data, err := pages[i].bytes()
		if err == nil {
			err = checkImage(data, t.Deep)
		}
		if diskError(err) {
			return err
		}
		errs[i] = err
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i, e := range errs {
		if e != nil {
			bad = append(bad, Problem{i + 1, strings.ToValidUTF8(pages[i].name, "?"), errText(e)})
		}
	}
	return bad, nil
}

func checkImage(data []byte, deep bool) error {
	var err error
	if deep {
		_, _, err = decode(data)
	} else if _, _, err = image.DecodeConfig(bytes.NewReader(data)); err != nil {
		_, _, err = decode(data) // for its explanation
	}
	var unsupported jpeg.UnsupportedError
	if errors.As(err, &unsupported) {
		return nil // a valid file of a rare kind that Go cannot decode
	}
	return err
}

// webpPages converts pages in place and returns how many changed. Pages that
// cannot be decoded, or would lose something, stay as they are.
func (t *task) webpPages(pages []entry) (changed int, err error) {
	converted := make([][]byte, len(pages))
	quality := t.Quality
	if quality == 0 {
		quality = t.Settings().Quality
	}
	err = t.each(len(pages), func(i int) error {
		if ext(pages[i].name) == ".webp" && !t.Reencode {
			return nil
		}
		data, err := pages[i].bytes()
		if err != nil {
			return err
		}
		out, err := encodeWebP(data, quality)
		if err != nil || !t.Larger && len(out) >= len(data) {
			return nil
		}
		converted[i] = out
		return nil
	})
	for i, b := range converted {
		if b != nil {
			name := pages[i].name
			pages[i] = entry{name: name[:len(name)-len(ext(name))] + ".webp", size: int64(len(b)), data: b}
			changed++
		}
	}
	return changed, err
}

var errKeep = errors.New("better left as it is")

// movingWebP says whether a page is an animated WebP. Decoding one gives only
// its first picture, so whoever encodes pages again must leave it alone.
func movingWebP(page []byte) bool {
	return len(page) > 20 && string(page[:4]) == "RIFF" && string(page[8:16]) == "WEBPVP8X" && page[20]&2 != 0
}

func encodeWebP(page []byte, quality int) ([]byte, error) {
	if movingWebP(page) {
		return nil, errKeep
	}
	m, format, err := decode(page)
	if err != nil {
		return nil, err
	}
	if format == "gif" {
		if g, err := gif.DecodeAll(bytes.NewReader(page)); err != nil || len(g.Image) > 1 {
			return nil, errKeep // animated
		}
	}
	var out bytes.Buffer
	err = webp.Encode(&out, m, webp.Options{Quality: quality, Method: webp.DefaultMethod})
	return out.Bytes(), err
}

// number names the pages page_0001.ext and so on.
func number(pages []entry, pad int) {
	for i := range pages {
		pages[i].name = pageName(i+1, pad, ext(pages[i].name))
	}
}

// unique resolves the clashes a changed extension can cause: 1.jpg and 1.png
// both becoming 1.webp.
func unique(entries []entry) {
	seen := map[string]bool{}
	for i, e := range entries {
		name := e.name
		for n := 2; seen[strings.ToLower(name)]; n++ {
			x := ext(e.name)
			name = e.name[:len(e.name)-len(x)] + "_" + strconv.Itoa(n) + x
		}
		entries[i].name = name
		seen[strings.ToLower(name)] = true
	}
}

// setTried remembers that the pages of an archive that are not WebP stay so.
func (a *App) setTried(p string) {
	st, err := os.Stat(p)
	if err == nil {
		_, err = a.info(p, st)
	}
	if err == nil {
		_, err = a.db.Exec(`UPDATE info SET tried = 1 WHERE path = ?`, p)
	}
	if err != nil {
		log.Printf("webp: %v", err) // tried again next time
	}
}

// converted tells whether none of the archives is worth converting to WebP.
func (a *App) converted(files []string) bool {
	for _, p := range files {
		st, err := os.Stat(p)
		if err == nil {
			_, err = a.info(p, st)
		}
		worth := true
		if err == nil {
			err = a.db.QueryRow(`SELECT `+worthWebP+` FROM info WHERE path = ?`, p).Scan(&worth)
		}
		if err != nil || worth {
			return false
		}
	}
	return true
}

func toWebP(t *task, p string) (res Result, err error) {
	s, err := openSource(p)
	if err != nil {
		return Result{}, err
	}
	defer func() {
		s.Close()
		if err == nil || errors.Is(err, errSkipped) {
			t.setTried(p)
		}
	}()
	defer t.mem.acquire(2 * s.size)()
	pages := s.pages()
	res = Result{Before: s.size, After: s.size, Pages: len(pages)}
	if len(pages) == 0 {
		return res, userError("noimages")
	}
	todo := 0
	for _, e := range pages {
		if ext(e.name) != ".webp" || t.Reencode {
			todo++
		}
	}
	if todo > 0 {
		if res.Changed, err = t.webpPages(pages); err != nil {
			return res, err
		}
	}
	if res.Changed == 0 {
		res.Note = "notsmaller"
		if todo == 0 {
			res.Note = "already"
		}
		return res, errSkipped
	}
	if t.KeepNames {
		unique(pages)
	} else {
		number(pages, max(4, padFor(len(pages))))
	}
	if ci := s.comicInfo(); ci != nil && t.KeepInfo {
		pages = append(pages, *ci)
	}
	res.After, err = t.rewrite("webp", s, pages)
	return res, err
}

func fromCBR(t *task, p string) (Result, error) {
	target := strings.TrimSuffix(p, filepath.Ext(p)) + ".cbz"
	res := Result{Output: target}
	old, err := os.Stat(target)
	if err == nil && !t.Overwrite {
		res.Note = "exists"
		return res, errSkipped
	}
	s, err := openSource(p)
	if err != nil {
		return res, err
	}
	defer s.Close()
	var unpacked int64
	for _, e := range s.entries {
		unpacked += e.size
	}
	defer t.mem.acquire(2 * unpacked)()
	if err := s.load(); err != nil {
		return res, err
	}
	pages := s.pages()
	res.Before, res.Pages = s.size, len(pages)
	if len(pages) == 0 {
		return res, userError("noimages")
	}
	for _, e := range pages {
		if len(e.data) == 0 {
			return res, userError("truncated")
		}
	}
	if t.WebP {
		if res.Changed, err = t.webpPages(pages); err != nil {
			return res, err
		}
	}
	number(pages, padFor(len(pages)))
	if ci := s.comicInfo(); ci != nil && t.KeepInfo {
		pages = append(pages, *ci)
	}
	data, err := buildZip(pages)
	if err != nil {
		return res, err
	}
	if t.ctx.Err() != nil {
		return res, t.ctx.Err()
	}
	if old != nil {
		err = t.replace(t.job, "cbr", target, etagOf(old), data, t.Permanent)
	} else {
		err = t.create(target, data)
	}
	if err != nil {
		return res, err
	}
	res.After = int64(len(data))
	if t.TrashSource {
		return res, t.discard(t.job, "cbr", p, s.etag, t.Permanent)
	}
	return res, nil
}

func stripInfo(t *task, p string) (Result, error) {
	s, err := openSource(p)
	if err != nil {
		return Result{}, err
	}
	defer s.Close()
	res := Result{Before: s.size, After: s.size}
	if s.comicInfo() == nil {
		res.Note = "noinfo"
		return res, errSkipped
	}
	defer t.mem.acquire(s.size)()
	var keep []entry
	for _, e := range s.entries {
		if !strings.EqualFold(e.name, comicInfoName) {
			keep = append(keep, e)
		}
	}
	if len(keep) == 0 {
		return res, userError("noimages")
	}
	res.Changed = 1
	res.After, err = t.rewrite("comicinfo", s, keep)
	return res, err
}

func deletePages(t *task, p string) (Result, error) {
	s, err := openSource(p)
	if err != nil {
		return Result{}, err
	}
	defer s.Close()
	pages := s.pages()
	res := Result{Before: s.size, After: s.size, Pages: len(pages)}
	text := t.Pages
	cut, chosen := t.Cuts[p]
	if chosen {
		text = cut.Pages
		if cut.Etag != s.etag {
			return res, errChanged // other pages have those numbers now
		}
	}
	gone, err := parsePages(text, len(pages))
	if err != nil {
		return res, err
	}
	res.Changed = len(gone)
	if len(gone) == 0 {
		res.Note = "nopages"
		return res, errSkipped
	}
	if len(gone) == len(pages) {
		if chosen { // a chapter that is there twice
			s.Close()
			res.After, res.Note = 0, "wholefile"
			return res, t.discard(t.job, "delete", p, s.etag, t.Permanent)
		}
		return res, userError("allpages")
	}
	defer t.mem.acquire(s.size)()
	var keep []entry
	for i, e := range pages {
		if !gone[i+1] {
			e.name = pageName(i+1, padFor(len(pages)), ext(e.name))
			keep = append(keep, e)
		}
	}
	if !t.KeepNames {
		number(keep, padFor(len(keep)))
	}
	if ci := s.comicInfo(); ci != nil {
		keep = append(keep, withPageCount(*ci, len(keep)))
	}
	res.After, err = t.rewrite("delete", s, keep)
	return res, err
}

// parsePages reads "1, 4, 7-10, last, last 2" (or "ultima", "ultime 2") for an
// archive of n pages. Numbers beyond the last page are ignored.
func parsePages(text string, n int) (map[int]bool, error) {
	out := map[int]bool{}
	add := func(a, b int) {
		for i := max(a, 1); i <= min(b, n); i++ {
			out[i] = true
		}
	}
	some := false
	for _, part := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		some = true
		if w := strings.FieldsFunc(part, unicode.IsSpace); w[0] == "last" || strings.HasPrefix(w[0], "ultim") {
			count := 1
			if len(w) > 1 {
				var err error
				if count, err = strconv.Atoi(w[1]); err != nil || count < 1 || len(w) > 2 {
					return nil, userError("badpages")
				}
			}
			add(n-count+1, n)
			continue
		}
		from, to, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(strings.TrimSpace(from))
		b := a
		if isRange && err == nil {
			b, err = strconv.Atoi(strings.TrimSpace(to))
		}
		if err != nil || a < 1 || b < a {
			return nil, userError("badpages")
		}
		add(a, b)
	}
	if !some {
		return nil, userError("badpages")
	}
	return out, nil
}

// load reads a whole RAR in one pass: the only way for solid archives, and the
// quickest for the others.
func (a *archive) load() error {
	if a.rar == "" {
		return nil
	}
	r, err := openRAR(a.rar)
	if err != nil {
		return err
	}
	defer r.Close()
	for i := 0; i < len(a.entries); {
		h, err := r.Next()
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		if err != nil {
			return err
		}
		if h.IsDir {
			continue
		}
		if a.entries[i].data, err = io.ReadAll(io.LimitReader(r, maxEntry)); err != nil {
			return err
		}
		i++
	}
	return nil
}
