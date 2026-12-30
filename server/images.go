package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"

	_ "github.com/gen2brain/webp" // system libwebp when present, else embedded
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
)

const (
	thumbWidth = 360
	maxPixels  = 150e6
)

var errNoPage = errors.New("no such page")

// decode reads a page whatever its extension says. The caller holds a core.
func decode(page []byte) (image.Image, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(page))
	if err != nil {
		if bytes.HasPrefix(bytes.ToLower(bytes.TrimSpace(page[:min(len(page), 64)])), []byte("<")) {
			return nil, "", errors.New("webpage") // a failed download saved as .jpg
		}
		return nil, "", errors.New("notimage")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || float64(cfg.Width)*float64(cfg.Height) > maxPixels {
		return nil, "", fmt.Errorf("impossible size: %dx%d", cfg.Width, cfg.Height)
	}
	m, _, err := image.Decode(bytes.NewReader(page))
	return m, format, err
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

func scale(src image.Image, r image.Rectangle, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, max(1, w), max(1, h)))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, r, draw.Over, nil)
	return dst
}

func shrink(src image.Image, r image.Rectangle) *image.RGBA {
	w := min(thumbWidth, r.Dx())
	return scale(src, r, w, r.Dy()*w/r.Dx())
}

func jpegBytes(m image.Image, quality int) ([]byte, error) {
	var out bytes.Buffer
	err := jpeg.Encode(&out, m, &jpeg.Options{Quality: quality})
	return out.Bytes(), err
}

// looksLikeCover tells a volume cover from the first page of a chapter: covers
// are colourful and have almost no pure white, while inside pages, coloured
// ones included, have white borders and balloons. Measured on this kind of
// library it is wrong for about one chapter in twelve, so it may only suggest.
func looksLikeCover(thumb *image.RGBA) bool {
	n, colour, white := 0, 0, 0
	for i := 0; i+3 < len(thumb.Pix); i += 4 * 3 {
		r, g, b := thumb.Pix[i], thumb.Pix[i+1], thumb.Pix[i+2]
		lo, hi := min(r, g, b), max(r, g, b)
		n++
		if hi-lo > 40 {
			colour++
		}
		if lo > 235 {
			white++
		}
	}
	return n > 0 && colour*10 > n*3 && white*10 < n
}

const coverPage = -1

// Thumb returns the small picture of a page, or of the cover for coverPage,
// and keeps it until the archive changes.
func (a *App) Thumb(p string, page int) ([]byte, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	etag := etagOf(st)
	var jpg []byte
	if a.db.QueryRow(`SELECT jpeg FROM thumbs WHERE path = ? AND page = ? AND etag = ?`, p, page, etag).Scan(&jpg) == nil {
		return jpg, nil
	}
	info, err := a.info(p, st)
	if err != nil {
		return nil, err
	}
	defer a.cpu.acquire(1)()
	ar, err := openArchive(p)
	if err != nil {
		return nil, err
	}
	defer ar.Close()
	pages := ar.pages()
	n := max(page, 0)
	if n >= len(pages) {
		return nil, errNoPage
	}
	data, err := pages[n].bytes()
	if err != nil {
		return nil, err
	}
	m, _, err := decode(data)
	if err != nil {
		return nil, err
	}
	r := m.Bounds()
	if page == coverPage {
		r = frontCover(r)
	}
	small := shrink(m, r)
	if page == coverPage {
		info.Wide, info.Cover = 0, 0
		if m.Bounds().Dx() > m.Bounds().Dy() {
			info.Wide = 1
		}
		if looksLikeCover(small) {
			info.Cover = 1
		}
		if _, err := a.db.Exec(`UPDATE info SET wide = ?, cover = ? WHERE path = ? AND etag = ?`,
			info.Wide, info.Cover, p, etag); err != nil {
			return nil, err
		}
	}
	if jpg, err = jpegBytes(small, 82); err != nil {
		return nil, err
	}
	_, err = a.db.Exec(`INSERT OR REPLACE INTO thumbs VALUES (?, ?, ?, ?)`, p, page, etag, jpg)
	return jpg, err
}

// ponytail: drops the oldest pictures by insertion, not by use; good enough
// until somebody browses more than this in a day.
const maxThumbs = 60_000 // about 2 GB

func (a *App) pruneThumbs() error {
	_, err := a.db.Exec(`DELETE FROM thumbs WHERE rowid IN (
		SELECT rowid FROM thumbs WHERE page <> -1 ORDER BY rowid DESC LIMIT -1 OFFSET ?)`, maxThumbs)
	return err
}
