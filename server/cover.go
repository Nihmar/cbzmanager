package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"path/filepath"
	"runtime"
	"strings"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	coverWidth   = 360
	maxPageBytes = 128 << 20 // a page larger than this is not a page
	maxPixels    = 150e6
)

// Each decode holds a full-resolution page in memory.
var decodeSlots = make(chan struct{}, min(runtime.NumCPU(), 8))

func isImage(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".tif", ".tiff":
		return !strings.HasPrefix(name, "__MACOSX/")
	}
	return false
}

// firstPage returns the first image of a CBZ in name order. Only the archive
// directory and that one entry are read from disk.
func firstPage(path string) ([]byte, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var first *zip.File
	for _, f := range z.File {
		if isImage(f.Name) && (first == nil || f.Name < first.Name) {
			first = f
		}
	}
	if first == nil {
		return nil, errors.New("no images in archive")
	}
	r, err := first.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxPageBytes+1))
	if err == nil && len(data) > maxPageBytes {
		err = errors.New("page too large")
	}
	return data, err
}

// frontCover narrows a landscape first page, normally a jacket scanned flat, to
// its front: the part left of the spine, which sits in the middle whether or
// not the flaps were scanned too.
// ponytail: assumes right-to-left books; western jackets have the front on the
// right, so this needs a per-series reading direction once there is one.
func frontCover(b image.Rectangle) image.Rectangle {
	w, h := b.Dx(), b.Dy()
	if w <= h {
		return b
	}
	cover, halfSpine := h*300/440, h*4/100
	left := max(0, w/2-halfSpine-cover)
	return image.Rect(b.Min.X+left, b.Min.Y, b.Min.X+min(w, left+cover), b.Max.Y)
}

func thumbnail(page []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	if float64(cfg.Width)*float64(cfg.Height) > maxPixels {
		return nil, fmt.Errorf("page too large: %dx%d", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	b := frontCover(src.Bounds())
	if b.Empty() {
		return nil, errors.New("empty page")
	}
	w := min(coverWidth, b.Dx())
	dst := image.NewRGBA(image.Rect(0, 0, w, max(1, b.Dy()*w/b.Dx())))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	var out bytes.Buffer
	err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 82})
	return out.Bytes(), err
}

// Cover returns the series thumbnail, kept in the index until the archive it
// comes from changes. etag identifies that archive.
func (l *Library) Cover(series string) (jpg []byte, etag string, err error) {
	abs, f, err := l.coverFile(series)
	if err != nil {
		return nil, "", err
	}
	etag = fmt.Sprintf(`"%x-%x"`, f.mtime, f.size)
	err = l.db.QueryRow(`SELECT jpeg FROM covers WHERE series = ? AND path = ? AND etag = ?`,
		series, f.path, etag).Scan(&jpg)
	if !errors.Is(err, sql.ErrNoRows) {
		return jpg, etag, err
	}
	decodeSlots <- struct{}{}
	defer func() { <-decodeSlots }()
	page, err := firstPage(abs)
	if err != nil {
		return nil, "", err
	}
	if jpg, err = thumbnail(page); err != nil {
		return nil, "", err
	}
	_, err = l.db.Exec(`INSERT OR REPLACE INTO covers VALUES (?, ?, ?, ?)`, series, f.path, etag, jpg)
	return jpg, etag, err
}
