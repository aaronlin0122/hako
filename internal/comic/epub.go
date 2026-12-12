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
	var pages []string
	for _, ref := range opf.Spine {
		it, ok := items[ref.IDRef]
		if !ok {
			continue
		}
		if strings.HasPrefix(it.kind, "image/") {
			pages = append(pages, it.href)
			continue
		}
		if src := pictureIn(files[it.href]); src != "" {
			pages = append(pages, resolve(path.Dir(it.href), src))
		}
	}
	// A book of text with a picture here and there is not a comic.
	if len(pages) == 0 || len(pages)*2 < len(opf.Spine) {
		return nil, ErrNotPictures
	}
	for _, pg := range pages {
		if files[pg] == nil || !IsPicture(pg) {
			return nil, ErrNotPictures
		}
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

// pictureIn returns the first picture a page of an EPUB shows: an <img>,
// or an <image> inside an <svg>, as fixed-layout books draw theirs.
func pictureIn(f *zip.File) string {
	if f == nil {
		return ""
	}
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	d := xml.NewDecoder(io.LimitReader(rc, 8<<20))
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
	for _, d := range enc.Data {
		for _, pg := range pages {
			if resolve("", d.CipherData.CipherReference.URI) == pg {
				return true
			}
		}
	}
	return false
}
