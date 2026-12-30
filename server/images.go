package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"

	"github.com/gen2brain/avif"   // like webp: the system library, else embedded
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
	var unsupported jpeg.UnsupportedError
	if errors.As(err, &unsupported) {
		return nil, "", err // a valid file of a rare kind
	}
	if err != nil {
		if bytes.HasPrefix(bytes.ToLower(bytes.TrimSpace(page[:min(len(page), 64)])), []byte("<")) {
			return nil, "", errors.New("webpage") // a failed download saved as .jpg
		}
		return nil, "", errors.New("notimage")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || float64(cfg.Width)*float64(cfg.Height) > maxPixels {
		return nil, "", fmt.Errorf("impossible size: %dx%d", cfg.Width, cfg.Height)
	}
	var m image.Image
	if format == "avif" {
		m, err = decodeAVIF(page)
	} else {
		m, _, err = image.Decode(bytes.NewReader(page))
	}
	if y, ok := m.(*image.NYCbCrA); ok && format == "webp" {
		m = studioRange(y)
	}
	if err == nil && format == "jpeg" {
		m = upright(m, orientation(page))
	}
	return m, format, err
}

// decodeAVIF makes up for what the library does with damaged files: half a file
// passes for a whole one, or makes it panic.
func decodeAVIF(page []byte) (m image.Image, err error) {
	for b := page; len(b) >= 8; { // the boxes the file is made of
		n := uint64(binary.BigEndian.Uint32(b))
		if n == 0 { // up to the end
			break
		}
		if n == 1 && len(b) >= 16 {
			n = binary.BigEndian.Uint64(b[8:])
		}
		if n < 8 || n > uint64(len(b)) {
			return nil, io.ErrUnexpectedEOF
		}
		b = b[n:]
	}
	defer func() {
		if recover() != nil {
			m, err = nil, avif.ErrDecode
		}
	}()
	return avif.Decode(bytes.NewReader(page), avif.Options{AutoRotate: true})
}

// orientation says how a JPEG asks to be turned when shown (EXIF tag 274): 1 is
// as it is, 5 to 8 swap width and height.
func orientation(jpg []byte) int {
	i := bytes.Index(jpg[:min(len(jpg), 64<<10)], []byte("Exif\x00\x00"))
	if i < 0 {
		return 1
	}
	tiff := jpg[i+6 : min(len(jpg), i+6+64<<10)]
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.LittleEndian
	if tiff[0] == 'M' {
		order = binary.BigEndian
	}
	at := int(order.Uint32(tiff[4:]))
	if at < 8 || at+2 > len(tiff) {
		return 1
	}
	for n, p := int(order.Uint16(tiff[at:])), at+2; n > 0 && p+12 <= len(tiff); n, p = n-1, p+12 {
		if order.Uint16(tiff[p:]) == 274 {
			return int(order.Uint16(tiff[p+8:]))
		}
	}
	return 1
}

// upright turns a picture the way browsers show it. Encoding it again loses the
// tag, so this has to happen to the pixels.
func upright(src image.Image, turn int) image.Image {
	if turn < 2 || turn > 8 {
		return src
	}
	b := src.Bounds()
	m := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(m, m.Rect, src, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	if turn > 4 {
		w, h = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			sx, sy := x, y
			if turn > 4 {
				sx, sy = y, x
			}
			if turn == 2 || turn == 3 || turn == 7 || turn == 8 {
				sx = b.Dx() - 1 - sx
			}
			if turn == 3 || turn == 4 || turn == 6 || turn == 7 {
				sy = b.Dy() - 1 - sy
			}
			copy(dst.Pix[dst.PixOffset(x, y):][:4], m.Pix[m.PixOffset(sx, sy):])
		}
	}
	return dst
}

// studioRange converts the colours of a WebP page. The decoder returns them in
// Go's type for JPEG, which counts from 0 to 255, while WebP stores luma from
// 16 to 235: read as they are, whites turn grey.
func studioRange(src *image.NYCbCrA) *image.NRGBA {
	b := src.Rect
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	clip := func(v int) uint8 { return uint8(max(0, min(v>>16, 255))) }
	for y := range b.Dy() {
		out := dst.Pix[y*dst.Stride:]
		for x := range b.Dx() {
			c := src.COffset(b.Min.X+x, b.Min.Y+y)
			l := (int(src.Y[src.YOffset(b.Min.X+x, b.Min.Y+y)])-16)*76309 + 1<<15
			u, v := int(src.Cb[c])-128, int(src.Cr[c])-128
			out[x*4] = clip(l + 104597*v)
			out[x*4+1] = clip(l - 53279*v - 25675*u)
			out[x*4+2] = clip(l + 132201*u)
			out[x*4+3] = src.A[src.AOffset(b.Min.X+x, b.Min.Y+y)]
		}
	}
	return dst
}

// frontCover narrows a landscape first page, normally a jacket scanned flat, to
// its front: the part beside the spine, which sits in the middle whether or
// not the flaps were scanned too. The front is left of it in books read from
// right to left.
func frontCover(b image.Rectangle, direction string) image.Rectangle {
	w, h := b.Dx(), b.Dy()
	if w <= h {
		return b
	}
	cover, halfSpine := h*300/440, h*4/100
	left := max(0, w/2-halfSpine-cover)
	r := image.Rect(b.Min.X+left, b.Min.Y, b.Min.X+min(w, left+cover), b.Max.Y)
	if direction == leftToRight {
		return image.Rect(b.Min.X+b.Max.X-r.Max.X, r.Min.Y, b.Min.X+b.Max.X-r.Min.X, r.Max.Y)
	}
	return r
}

func scale(src image.Image, r image.Rectangle, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, max(1, w), max(1, h)))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, r, draw.Over, nil)
	return dst
}

// liveliest cuts a cover out of a long strip, where there is most to see: many
// begin with a blank stretch.
func liveliest(m *image.RGBA) *image.RGBA {
	w, h := m.Rect.Dx(), m.Rect.Dx()*440/300
	best, top := -1.0, 0
	for y := 0; y+h <= m.Rect.Dy(); y += h / 4 {
		var n, sum, squares float64
		for i := y * m.Stride; i < (y+h)*m.Stride; i += 4 * 7 {
			l := float64(m.Pix[i]) + float64(m.Pix[i+1]) + float64(m.Pix[i+2])
			n, sum, squares = n+1, sum+l, squares+l*l
		}
		if v := squares/n - sum/n*sum/n; v > best {
			best, top = v, y
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Rect, m, image.Pt(0, top), draw.Src)
	return out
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
	return n > 0 && colour*10 > n*3 && white*20 < n*3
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
		d, err := a.direction(a.seriesDir(p))
		if err != nil {
			return nil, err
		}
		r = frontCover(r, d.use())
	}
	small := shrink(m, r)
	if page == coverPage && r.Dy() > r.Dx()*22/10 {
		small = liveliest(small)
	}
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
	// Covers of strips were once kept whole: no other is this large.
	if _, err := a.db.Exec(`DELETE FROM thumbs WHERE page = -1 AND length(jpeg) > 200000`); err != nil {
		return err
	}
	_, err := a.db.Exec(`DELETE FROM thumbs WHERE rowid IN (
		SELECT rowid FROM thumbs WHERE page <> -1 ORDER BY rowid DESC LIMIT -1 OFFSET ?)`, maxThumbs)
	return err
}
