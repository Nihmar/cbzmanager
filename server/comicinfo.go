package main

import (
	"bytes"
	"encoding/xml"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// infoFields are the elements of ComicInfo.xml in the order they are written,
// the same as in src/ucomicinfo.pas.
var infoFields = strings.Fields(`Title Series Number Count Volume AlternateSeries AlternateNumber AlternateCount
	Summary Notes Year Month Day Writer Penciller Inker Colorist Letterer CoverArtist Editor Publisher Imprint
	Genre Tags Web PageCount LanguageISO Format BlackAndWhite Manga Characters Teams Locations ScanInformation
	StoryArc StoryArcNumber SeriesGroup AgeRating CommunityRating`)

// ComicInfo holds the known fields as text and keeps the elements it does not
// know, such as Pages, as they were.
type ComicInfo struct {
	Fields map[string]string
	extra  []byte
}

func parseComicInfo(data []byte) (*ComicInfo, error) {
	var doc struct {
		Children []struct {
			XMLName xml.Name
			Attrs   []xml.Attr `xml:",any,attr"`
			Text    string     `xml:",chardata"`
			Inner   string     `xml:",innerxml"`
		} `xml:",any"`
	}
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	d.CharsetReader = func(charset string, r io.Reader) (io.Reader, error) {
		b, err := io.ReadAll(r)
		if strings.HasPrefix(strings.ToLower(charset), "utf") {
			return bytes.NewReader(b), err
		}
		var out []rune // Latin-1, and close enough for Windows-1252
		for _, c := range b {
			out = append(out, rune(c))
		}
		return strings.NewReader(string(out)), err
	}
	if err := d.Decode(&doc); err != nil {
		return nil, userError("badxml")
	}
	c := &ComicInfo{Fields: map[string]string{}}
	for _, e := range doc.Children {
		name := e.XMLName.Local
		if slices.Contains(infoFields, name) {
			if s := strings.TrimSpace(e.Text); s != "" {
				c.Fields[name] = s
			}
			continue
		}
		var b bytes.Buffer
		b.WriteString("  <" + name)
		for _, a := range e.Attrs {
			b.WriteString(" " + a.Name.Local + `="`)
			xml.EscapeText(&b, []byte(a.Value))
			b.WriteByte('"')
		}
		b.WriteString(">" + e.Inner + "</" + name + ">\n")
		c.extra = append(c.extra, b.Bytes()...)
	}
	return c, nil
}

func (c *ComicInfo) bytes() []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" +
		`<ComicInfo xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + "\n")
	for _, f := range infoFields {
		if v := strings.TrimSpace(c.Fields[f]); v != "" {
			b.WriteString("  <" + f + ">")
			xml.EscapeText(&b, []byte(v))
			b.WriteString("</" + f + ">\n")
		}
	}
	b.Write(c.extra)
	b.WriteString("</ComicInfo>\n")
	return b.Bytes()
}

func (c *ComicInfo) entry() entry {
	b := c.bytes()
	return entry{name: comicInfoName, size: int64(len(b)), data: b}
}

// volumeInfo describes a volume made of the chapters from first to last.
func volumeInfo(series string, volume, first, last, pages int) *ComicInfo {
	number := strconv.Itoa(volume)
	if first > 0 && last > 0 {
		number = strconv.Itoa(first) + "-" + strconv.Itoa(last)
	}
	return &ComicInfo{Fields: map[string]string{
		"Series": series, "Volume": strconv.Itoa(volume), "Number": number,
		"Title": series + " Vol." + strconv.Itoa(volume), "PageCount": strconv.Itoa(pages), "Manga": "Unknown",
	}}
}

// infoFromName is what the file name says about an archive.
func infoFromName(name string, pages int) map[string]string {
	out := map[string]string{"PageCount": strconv.Itoa(pages)}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	switch kind, n := classify(name); kind {
	case Volume:
		out["Series"] = strings.TrimSpace(base[:strings.LastIndex(base, " V")])
		out["Volume"] = strconv.Itoa(n)
		out["Number"] = strconv.Itoa(n)
	case Chapter:
		out["Series"] = seriesOf(name)
		// "0010_5" is chapter 10.5
		tag := strings.TrimSpace(base[strings.LastIndex(base, " -")+2:])
		_, part, _ := strings.Cut(tag, "_")
		out["Number"] = strconv.Itoa(n)
		if part != "" {
			out["Number"] += "." + strings.ReplaceAll(part, "_", ".")
		}
	case Special:
		out["Series"] = seriesOf(name)
		out["Number"] = strings.TrimSpace(base[strings.LastIndex(base, " -")+2:])
	}
	return out
}

// withPageCount corrects the number of pages, when the file states one.
func withPageCount(e entry, pages int) entry {
	data, err := e.bytes()
	if err != nil {
		return e
	}
	c, err := parseComicInfo(data)
	if err != nil || c.Fields["PageCount"] == "" || c.Fields["PageCount"] == strconv.Itoa(pages) {
		return e
	}
	c.Fields["PageCount"] = strconv.Itoa(pages)
	return c.entry()
}

// writeInfo changes the given fields in one archive and leaves the others. A
// file without metadata gets what its name says too.
func writeInfo(t *task, p string) (Result, error) {
	s, err := openSource(p)
	if err != nil {
		return Result{}, err
	}
	defer s.Close()
	pages := len(s.pages())
	res := Result{Before: s.size, After: s.size, Pages: pages}
	c := &ComicInfo{Fields: map[string]string{}}
	old := s.comicInfo()
	var before []byte
	if old != nil {
		if before, err = old.bytes(); err != nil {
			return res, err
		}
		if c, err = parseComicInfo(before); err != nil && !t.Force {
			return res, err
		} else if err != nil {
			c = &ComicInfo{Fields: map[string]string{}}
		}
	}
	for k, v := range t.Fields {
		if !slices.Contains(infoFields, k) {
			return res, userError("badrequest")
		}
		c.Fields[k] = v
	}
	if t.FromName || old == nil {
		for k, v := range infoFromName(filepath.Base(p), pages) {
			if _, typed := t.Fields[k]; !typed {
				c.Fields[k] = v
			}
		}
	}
	if same, err := parseComicInfo(before); err == nil && bytes.Equal(same.bytes(), c.bytes()) {
		res.Note = "same"
		return res, errSkipped
	}
	defer t.mem.acquire(s.size)()
	var out []entry
	for _, e := range s.entries {
		if !strings.EqualFold(e.name, comicInfoName) {
			out = append(out, e)
		}
	}
	res.Changed = 1
	res.After, err = t.rewrite("metadata", s, append(out, c.entry()))
	return res, err
}
