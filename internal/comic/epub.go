package comic

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"net/url"
	"path"
	"strings"
)

// epubPages lists the pictures of an EPUB made of them, such as a manga
// bought as one: each part of its reading order is a picture, or a page
// that shows one. A book of text has none, or few, and is refused, as is
// one locked with DRM.
func epubPages(p string) ([]string, error) {
	r, err := zip.OpenReader(p)
	if err != nil {
		return nil, ErrUnreadable
	}
	defer r.Close()
	files := map[string]*zip.File{}
	for _, f := range r.File {
		files[f.Name] = f
	}
	var container struct {
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := readXML(files["META-INF/container.xml"], &container); err != nil || len(container.Rootfiles) == 0 {
		return nil, ErrUnreadable
	}
	opfPath := container.Rootfiles[0].Path
	var opf struct {
		Items []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
			Type string `xml:"media-type,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := readXML(files[opfPath], &opf); err != nil {
		return nil, ErrUnreadable
	}
	type item struct{ href, kind string }
	items := map[string]item{}
	for _, it := range opf.Items {
		items[it.ID] = item{resolve(path.Dir(opfPath), it.Href), it.Type}
	}
	// A reading order far longer than a volume may be is refused before
	// its pages are opened one by one.
	if len(opf.Spine) > 2*maxPages {
		return nil, ErrUnreadable
	}
	var pages []string
	shows := map[string]string{}
	budget := int64(maxMarkup)
	// A picture is a page once: a spine naming one picture thousands of
	// times would else make thousands of pages of a small file.
	listed := map[string]bool{}
	add := func(pg string) {
		if !listed[pg] {
			listed[pg] = true
			pages = append(pages, pg)
		}
	}
	for _, ref := range opf.Spine {
		it, ok := items[ref.IDRef]
		if !ok {
			continue
		}
		if strings.HasPrefix(it.kind, "image/") {
			add(it.href)
			continue
		}
		src, seen := shows[it.href]
		if !seen {
			src = pictureIn(files[it.href], &budget)
			shows[it.href] = src
		}
		if src != "" {
			add(resolve(path.Dir(it.href), src))
		}
	}
	// A book of text with a picture here and there is not a comic.
	if len(pages) == 0 || len(pages)*2 < len(opf.Spine) {
		return nil, ErrNotPictures
	}
	var unpacked uint64
	for _, pg := range pages {
		if files[pg] == nil || !IsPicture(pg) {
			return nil, ErrNotPictures
		}
		unpacked = addUnpacked(unpacked, files[pg].UncompressedSize64)
	}
	if unpacked > maxUnpacked {
		return nil, ErrTooLarge
	}
	if locked(files["META-INF/encryption.xml"], pages) {
		return nil, ErrEncrypted
	}
	return pages, nil
}

// resolve joins an EPUB's link, relative and URL-escaped, to the folder of
// the file it is in.
func resolve(dir, href string) string {
	if u, err := url.Parse(href); err == nil {
		href = u.Path
	}
	return strings.TrimPrefix(path.Join(dir, href), "/")
}

func readXML(f *zip.File, v any) error {
	if f == nil {
		return io.ErrUnexpectedEOF
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	return xml.NewDecoder(io.LimitReader(rc, 8<<20)).Decode(v)
}

// maxMarkup is the most of an EPUB's pages read, all together, to find
// the pictures they show: a page that shows one is a few hundred bytes.
const maxMarkup = 256 << 20

// pictureIn returns the first picture a page of an EPUB shows: an <img>,
// or an <image> inside an <svg>, as fixed-layout books draw theirs. What
// it reads is taken from budget; a page past it shows nothing.
func pictureIn(f *zip.File, budget *int64) string {
	if f == nil || *budget <= 0 {
		return ""
	}
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	lr := &io.LimitedReader{R: rc, N: min(*budget, 1<<20)}
	defer func(n int64) { *budget -= n - lr.N }(lr.N)
	d := xml.NewDecoder(lr)
	d.Strict = false
	d.AutoClose = xml.HTMLAutoClose
	d.Entity = xml.HTMLEntity
	for {
		t, err := d.Token()
		if err != nil {
			return ""
		}
		el, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		for _, a := range el.Attr {
			switch {
			case el.Name.Local == "img" && a.Name.Local == "src",
				el.Name.Local == "image" && a.Name.Local == "href":
				return a.Value
			}
		}
	}
}

// locked reports whether encryption.xml lists any of the pages: DRM. Fonts
// listed there are only obfuscated, which leaves the pictures readable.
func locked(f *zip.File, pages []string) bool {
	if f == nil {
		return false
	}
	var enc struct {
		Data []struct {
			CipherData struct {
				CipherReference struct {
					URI string `xml:",attr"`
				}
			}
		} `xml:"EncryptedData"`
	}
	if readXML(f, &enc) != nil {
		return true
	}
	hidden := make(map[string]bool, len(enc.Data))
	for _, d := range enc.Data {
		hidden[resolve("", d.CipherData.CipherReference.URI)] = true
	}
	for _, pg := range pages {
		if hidden[pg] {
			return true
		}
	}
	return false
}
