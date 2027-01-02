package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
)

const (
	maxDownload = 64 << 20
	searchLimit = 30
	// Says what is calling and nothing about who runs it.
	userAgent = "ComicArchiveManager/2.0"
)

// internet fetches images for the user. Addresses may come from anywhere, so
// it refuses to connect to this computer and to private networks.
type internet struct{ client *http.Client }

var carrierNAT = netip.MustParsePrefix("100.64.0.0/10") // also Tailscale

func publicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := ap.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || carrierNAT.Contains(ip) {
		return userError("privateaddress")
	}
	return nil
}

func newInternet() *internet {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}
	return &internet{&http.Client{
		Timeout: 60 * time.Second,
		// No proxy from the environment: it would do the connecting for us.
		Transport: &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute},
	}}
}

func (n *internet) get(ctx context.Context, address string, limit int64) ([]byte, error) {
	return n.ask(ctx, address, "", limit)
}

// ask posts the JSON in body, or only gets the address when there is none.
func (n *internet) ask(ctx context.Context, address, body string, limit int64) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, userError("badaddress")
	}
	method := "GET"
	if body != "" {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, address, strings.NewReader(body))
	if err != nil {
		return nil, userError("badaddress")
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := n.client.Do(req)
	if err != nil {
		var user userError
		if errors.As(err, &user) {
			return nil, user
		}
		return nil, userError("unreachable")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, userError("toomany")
	}
	if res.StatusCode != http.StatusOK {
		return nil, userError("unreachable")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, userError("unreachable")
	}
	if int64(len(b)) > limit {
		return nil, userError("toolarge")
	}
	return b, nil
}

// Found is one image of a search.
type Found struct {
	Source  string `json:"source"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Thumb   string `json:"thumb"`
	Page    string `json:"page"`
	License string `json:"license"`
}

// fetchJSON decodes an answer into T.
func fetchJSON[T any](ctx context.Context, n *internet, address string) (T, error) {
	return postJSON[T](ctx, n, address, "")
}

func postJSON[T any](ctx context.Context, n *internet, address, body string) (v T, err error) {
	b, err := n.ask(ctx, address, body, 8<<20)
	if err == nil && json.Unmarshal(b, &v) != nil {
		err = userError("badanswer")
	}
	return v, err
}

type finder func(ctx context.Context, n *internet, q string) ([]Found, error)

// The requests are those of src/uimgsrc.pas, except for
// the Met, which has replaced its search, and AniList, which is not there.
var sources = map[string]finder{
	"mangadex": mangaDex, "anilist": aniList, "openverse": openverse, "wikimedia": wikimedia, "openlibrary": openLibrary, "artic": artInstitute,
	"met": metMuseum, "cleveland": cleveland, "wellcome": wellcome, "nasa": nasa,
}

// search asks one source, or all of them and mixes what they find.
func (n *internet) search(ctx context.Context, name, q string) ([]Found, error) {
	if q == "" {
		return []Found{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if s, ok := sources[name]; ok {
		found, err := s(ctx, n, url.QueryEscape(q))
		return label(found, name), err
	}
	if name != "all" {
		return nil, userError("badrequest")
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	lists := map[string][]Found{}
	var first error
	for name, s := range sources {
		if name == "artic" {
			continue // finds titles, but its pictures are often behind a browser check
		}
		wg.Go(func() {
			found, err := s(ctx, n, url.QueryEscape(q))
			mu.Lock()
			defer mu.Unlock()
			lists[name] = label(found, name)
			first = cmp.Or(first, err)
		})
	}
	wg.Wait()
	out := []Found{}
	names := []string{"mangadex", "anilist", "openlibrary", "openverse", "wikimedia", "met", "cleveland", "wellcome", "nasa"}
	for i := range searchLimit {
		for _, name := range names {
			if i < len(lists[name]) {
				out = append(out, lists[name][i])
			}
		}
	}
	if len(out) == 0 {
		return out, first
	}
	return out, nil
}

func label(found []Found, name string) []Found {
	found = slices.DeleteFunc(found, func(f Found) bool { return f.URL == "" })
	for i := range found {
		found[i].Source = name
		found[i].Thumb = cmp.Or(found[i].Thumb, found[i].URL)
	}
	if found == nil {
		return []Found{}
	}
	return found
}

func titled(title, year, author string) string {
	title = cmp.Or(title, "?")
	if year != "" && year != "0" {
		title += " (" + year + ")"
	}
	if author != "" {
		title += " - " + author
	}
	return title
}

const limitText = "30" // searchLimit

func openverse(ctx context.Context, n *internet, q string) (out []Found, err error) {
	v, err := fetchJSON[struct {
		Results []struct{ Title, URL, Thumbnail, Foreign_landing_url, License string }
	}](ctx, n, "https://api.openverse.org/v1/images/?page_size=20&q="+q) // more needs an account
	for _, r := range v.Results {
		out = append(out, Found{Title: r.Title, URL: r.URL, Thumb: r.Thumbnail, Page: r.Foreign_landing_url, License: r.License})
	}
	return out, err
}

func wikimedia(ctx context.Context, n *internet, q string) (out []Found, err error) {
	v, err := fetchJSON[struct {
		Error struct{ Code string }
		Query struct {
			Pages map[string]struct {
				Title     string
				Index     int
				Imageinfo []struct {
					URL, Thumburl, Descriptionurl, Mime string
					Extmetadata                         map[string]struct{ Value any }
				}
			}
		}
	}](ctx, n, "https://commons.wikimedia.org/w/api.php?action=query&generator=search&gsrnamespace=6&gsrlimit="+limitText+
		"&prop=imageinfo&iiprop=url%7Cextmetadata%7Cmime&iiurlwidth=320&format=json&gsrsearch="+q)
	if err == nil && v.Error.Code != "" { // it answers 200 when overloaded
		err = userError("toomany")
	}
	order := map[string]int{}
	for _, p := range v.Query.Pages {
		if len(p.Imageinfo) == 0 || !strings.HasPrefix(p.Imageinfo[0].Mime, "image/") || strings.Contains(p.Imageinfo[0].Mime, "svg") {
			continue // the search also returns books and sounds
		}
		i := p.Imageinfo[0]
		license, _ := i.Extmetadata["LicenseShortName"].Value.(string)
		out = append(out, Found{Title: strings.TrimPrefix(p.Title, "File:"), URL: i.URL, Thumb: i.Thumburl, Page: i.Descriptionurl, License: license})
		order[i.URL] = p.Index
	}
	slices.SortFunc(out, func(a, b Found) int { return cmp.Compare(order[a.URL], order[b.URL]) })
	return out, err
}

func openLibrary(ctx context.Context, n *internet, q string) (out []Found, err error) {
	v, err := fetchJSON[struct {
		Docs []struct {
			Key, Title         string
			Author_name        []string
			Cover_i            int
			First_publish_year int
		}
	}](ctx, n, "https://openlibrary.org/search.json?limit="+limitText+"&fields=key,title,author_name,cover_i,first_publish_year&q="+q)
	for _, d := range v.Docs {
		if d.Cover_i <= 0 {
			continue
		}
		cover := "https://covers.openlibrary.org/b/id/" + strconv.Itoa(d.Cover_i)
		out = append(out, Found{Title: titled(d.Title, strconv.Itoa(d.First_publish_year), strings.Join(d.Author_name[:min(1, len(d.Author_name))], "")),
			URL: cover + "-L.jpg?default=false", Thumb: cover + "-M.jpg?default=false", Page: "https://openlibrary.org" + d.Key, License: "publisher"})
	}
	return out, err
}

func artInstitute(ctx context.Context, n *internet, q string) (out []Found, err error) {
	v, err := fetchJSON[struct {
		Data []struct {
			ID                                          int
			Title, Artist_title, Date_display, Image_id string
			Is_public_domain                            bool
		}
	}](ctx, n, "https://api.artic.edu/api/v1/artworks/search?limit="+limitText+"&fields=id,title,artist_title,date_display,image_id,is_public_domain&q="+q)
	for _, d := range v.Data {
		if d.Image_id == "" {
			continue
		}
		f := Found{Title: titled(d.Title, d.Date_display, d.Artist_title), URL: "https://www.artic.edu/iiif/2/" + d.Image_id + "/full/843,/0/default.jpg",
			Thumb: "https://www.artic.edu/iiif/2/" + d.Image_id + "/full/200,/0/default.jpg", Page: "https://www.artic.edu/artworks/" + strconv.Itoa(d.ID), License: "copyright"}
		if d.Is_public_domain {
			f.License = "publicdomain"
		}
		out = append(out, f)
	}
	return out, err
}

func metMuseum(ctx context.Context, n *internet, q string) ([]Found, error) {
	v, err := fetchJSON[struct{ ObjectIDs []int }](ctx, n, "https://collectionapi.metmuseum.org/public/collection/v1.1/search?hasImages=true&limit=12&q="+q)
	if err != nil {
		return nil, err
	}
	ids := v.ObjectIDs[:min(len(v.ObjectIDs), 12)] // one request each
	out := make([]Found, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			o, err := fetchJSON[struct {
				Title, ArtistDisplayName, ObjectDate, PrimaryImage, PrimaryImageSmall, ObjectURL string
				IsPublicDomain                                                                   bool
			}](ctx, n, fmt.Sprint("https://collectionapi.metmuseum.org/public/collection/v1/objects/", id))
			if err != nil {
				return
			}
			out[i] = Found{Title: titled(o.Title, o.ObjectDate, o.ArtistDisplayName), URL: o.PrimaryImage, Thumb: o.PrimaryImageSmall, Page: o.ObjectURL, License: "copyright"}
			if o.IsPublicDomain {
				out[i].License = "publicdomain"
			}
		})
	}
	wg.Wait()
	return out, nil
}

func cleveland(ctx context.Context, n *internet, q string) (out []Found, err error) {
	v, err := fetchJSON[struct {
		Data []struct {
			Title, Creation_date, URL, Share_license_status string
			Creators                                        []struct{ Description string }
			Images                                          struct{ Web, Print struct{ URL string } }
		}
	}](ctx, n, "https://openaccess-api.clevelandart.org/api/artworks/?limit="+limitText+"&has_image=1&fields=id,title,creators,creation_date,images,url,share_license_status&q="+q)
	for _, d := range v.Data {
		author := ""
		if len(d.Creators) > 0 {
			author = d.Creators[0].Description
		}
		out = append(out, Found{Title: titled(d.Title, d.Creation_date, author), URL: cmp.Or(d.Images.Print.URL, d.Images.Web.URL),
			Thumb: d.Images.Web.URL, Page: d.URL, License: d.Share_license_status})
	}
	return out, err
}

func wellcome(ctx context.Context, n *internet, q string) (out []Found, err error) {
	v, err := fetchJSON[struct {
		Results []struct {
			ID, Title string
			Thumbnail struct {
				URL     string
				License struct{ Label string }
			}
		}
	}](ctx, n, "https://api.wellcomecollection.org/catalogue/v2/works?pageSize="+limitText+"&include=items&query="+q)
	for _, r := range v.Results {
		out = append(out, Found{Title: r.Title, URL: wellcomeFull(r.Thumbnail.URL), Thumb: r.Thumbnail.URL,
			Page: "https://wellcomecollection.org/works/" + r.ID, License: r.Thumbnail.License.Label})
	}
	return out, err
}

// wellcomeFull turns a IIIF thumbnail, .../full/!200,200/0/default.jpg, into
// a page-sized picture.
func wellcomeFull(thumb string) string {
	head, _, ok := strings.Cut(thumb, "/full/")
	if !ok {
		return thumb
	}
	return strings.Replace(head, "/thumbs/", "/image/", 1) + "/full/1200,/0/default.jpg"
}

func nasa(ctx context.Context, n *internet, q string) (out []Found, err error) {
	v, err := fetchJSON[struct {
		Collection struct {
			Items []struct {
				Links []struct{ Href string }
				Data  []struct{ Title, Nasa_id string }
			}
		}
	}](ctx, n, "https://images-api.nasa.gov/search?media_type=image&page_size="+limitText+"&q="+q)
	for _, i := range v.Collection.Items {
		if len(i.Links) == 0 || len(i.Data) == 0 {
			continue
		}
		thumb := strings.Replace(i.Links[0].Href, "http://", "https://", 1)
		out = append(out, Found{Title: i.Data[0].Title, URL: strings.Replace(thumb, "~thumb.jpg", "~orig.jpg", 1), Thumb: thumb,
			Page: "https://images.nasa.gov/details/" + url.PathEscape(i.Data[0].Nasa_id), License: "NASA"})
	}
	return out, err
}

func mangaDex(ctx context.Context, n *internet, q string) (out []Found, err error) {
	manga, err := fetchJSON[struct {
		Data []struct {
			ID         string
			Attributes struct{ Title map[string]string }
		}
	}](ctx, n, "https://api.mangadex.org/manga?limit=5&title="+q)
	if err != nil || len(manga.Data) == 0 {
		return nil, err
	}
	titles, rank := map[string]string{}, map[string]int{}
	address := "https://api.mangadex.org/cover?limit=100&order%5Bvolume%5D=asc"
	for i, m := range manga.Data {
		title := m.Attributes.Title["en"]
		for _, t := range m.Attributes.Title {
			title = cmp.Or(title, t)
		}
		titles[m.ID], rank["https://mangadex.org/title/"+m.ID] = title, i
		address += "&manga%5B%5D=" + url.QueryEscape(m.ID)
	}
	covers, err := fetchJSON[struct {
		Data []struct {
			Attributes    struct{ FileName, Volume, Locale string }
			Relationships []struct{ ID, Type string }
		}
	}](ctx, n, address)
	for _, c := range covers.Data {
		id := ""
		for _, r := range c.Relationships {
			if r.Type == "manga" {
				id = r.ID
			}
		}
		if id == "" || c.Attributes.FileName == "" {
			continue
		}
		title := titles[id]
		if c.Attributes.Volume != "" {
			title += " Vol. " + c.Attributes.Volume
		}
		if c.Attributes.Locale != "" {
			title += " [" + c.Attributes.Locale + "]"
		}
		full := "https://uploads.mangadex.org/covers/" + id + "/" + c.Attributes.FileName
		out = append(out, Found{Title: title, URL: full, Thumb: full + ".512.jpg", Page: "https://mangadex.org/title/" + id, License: "publisher"})
	}
	// Best matching series first; within it the volumes are in order already.
	slices.SortStableFunc(out, func(a, b Found) int { return cmp.Compare(rank[a.Page], rank[b.Page]) })
	return out, err
}

// aniList has one cover for each series, webtoons included.
func aniList(ctx context.Context, n *internet, q string) (out []Found, err error) {
	words, err := url.QueryUnescape(q)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{"variables": map[string]string{"q": words},
		"query": `query($q:String){Page(perPage:` + limitText + `){media(search:$q,type:MANGA){title{english romaji} synonyms startDate{year} coverImage{extraLarge large} siteUrl}}}`})
	v, err := postJSON[struct {
		Data struct {
			Page struct {
				Media []struct {
					Title      struct{ English, Romaji string }
					Synonyms   []string
					StartDate  struct{ Year int }
					CoverImage struct{ ExtraLarge, Large string }
					SiteURL    string
				}
			}
		}
	}](ctx, n, "https://graphql.anilist.co", string(body))
	for _, m := range v.Data.Page.Media {
		title := cmp.Or(m.Title.English, m.Title.Romaji)
		for _, t := range append(m.Synonyms, m.Title.Romaji) { // the name the user knows it by
			if onlyLetters(t) == onlyLetters(words) && onlyLetters(title) != onlyLetters(words) {
				title = t
			}
		}
		out = append(out, Found{Title: titled(title, strconv.Itoa(m.StartDate.Year), ""),
			URL: m.CoverImage.ExtraLarge, Thumb: m.CoverImage.Large, Page: m.SiteURL, License: "publisher"})
	}
	return out, err
}

// onlyLetters tells whether two titles are the same whatever their signs.
func onlyLetters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
