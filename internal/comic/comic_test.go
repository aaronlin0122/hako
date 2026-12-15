package comic

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// page makes a page whose width tells which it is: 100 + n pixels.
func page(t *testing.T, n int, asJPEG bool) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 100+n, 150))
	for i := range img.Pix {
		img.Pix[i] = uint8(20 * n)
	}
	var buf bytes.Buffer
	var err error
	if asJPEG {
		err = jpeg.Encode(&buf, img, nil)
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// widths walks v and returns each page's width, in reading order.
func widths(t *testing.T, v *Volume) []int {
	t.Helper()
	got := make([]int, v.Pages())
	err := v.Walk(context.Background(), func(i int, data []byte) error {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return err
		}
		got[i] = cfg.Width
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func writeZip(t *testing.T, p string, files map[string][]byte, order ...string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, name := range order {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fw.Write(files[name])
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestZip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "vol.cbz")
	files := map[string][]byte{
		"vol/p10.png":           page(t, 10, false),
		"vol/p2.jpg":            page(t, 2, true),
		"vol/p1.png":            page(t, 1, false),
		"__MACOSX/vol/._p1.png": []byte("junk"),
		"vol/.hidden.png":       []byte("junk"),
		"vol/info.txt":          []byte("not a page"),
	}
	writeZip(t, p, files, "vol/p10.png", "vol/p2.jpg", "vol/p1.png", "__MACOSX/vol/._p1.png", "vol/.hidden.png", "vol/info.txt")
	v, err := Open(context.Background(), p)
	if err != nil || v.Format != FormatZip || v.Pages() != 3 {
		t.Fatalf("Open = %+v, %v", v, err)
	}
	if got := widths(t, v); !slices.Equal(got, []int{101, 102, 110}) {
		t.Errorf("widths = %v", got)
	}

	empty := filepath.Join(dir, "empty.zip")
	writeZip(t, empty, map[string][]byte{"a.txt": []byte("x")}, "a.txt")
	if _, err := Open(context.Background(), empty); !errors.Is(err, ErrNoPages) {
		t.Errorf("Open(no pictures) = %v", err)
	}
	if _, err := Open(context.Background(), filepath.Join(dir, "vol.tar")); !errors.Is(err, ErrUnknownFormat) {
		t.Errorf("Open(.tar) = %v", err)
	}

	// Pages whose headers add up past maxUnpacked: refused before a byte
	// is unpacked.
	big := filepath.Join(dir, "big.zip")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for i := range 3 {
		if _, err := w.CreateRaw(&zip.FileHeader{Name: fmt.Sprintf("p%d.png", i), UncompressedSize64: maxUnpacked / 2}); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	f.Close()
	if _, err := Open(context.Background(), big); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Open(too large) = %v", err)
	}
}

func TestFolder(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"第2話/p1.png":  page(t, 3, false),
		"第10話/p1.png": page(t, 4, false),
		"第1話/p2.png":  page(t, 2, false),
		"第1話/p1.png":  page(t, 1, false),
		"Thumbs.db":   []byte("junk"),
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, data, 0o644)
	}
	v, err := Open(context.Background(), dir)
	if err != nil || v.Format != FormatFolder {
		t.Fatalf("Open = %+v, %v", v, err)
	}
	if got := widths(t, v); !slices.Equal(got, []int{101, 102, 103, 104}) {
		t.Errorf("widths = %v", got)
	}
}

func TestRar(t *testing.T) {
	v, err := Open(context.Background(), "testdata/pages.rar")
	if err != nil || v.Format != FormatRar {
		t.Fatalf("Open = %+v, %v", v, err)
	}
	if got := widths(t, v); !slices.Equal(got, []int{101, 102, 110}) {
		t.Errorf("widths = %v", got)
	}
	if _, err := Open(context.Background(), "testdata/locked.rar"); !errors.Is(err, ErrEncrypted) {
		t.Errorf("Open(locked) = %v", err)
	}
}

func TestSevenZip(t *testing.T) {
	v, err := Open(context.Background(), "testdata/pages.7z")
	if err != nil || v.Format != Format7z {
		t.Fatalf("Open = %+v, %v", v, err)
	}
	if got := widths(t, v); !slices.Equal(got, []int{101, 102, 110}) {
		t.Errorf("widths = %v", got)
	}
	// The names are locked too: nothing can be listed.
	if _, err := Open(context.Background(), "testdata/locked.7z"); !errors.Is(err, ErrEncrypted) {
		t.Errorf("Open(locked) = %v", err)
	}
	// Only the files are locked: the pages list, but cannot be read.
	v, err = Open(context.Background(), "testdata/locked-pages.7z")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Walk(context.Background(), func(int, []byte) error { return nil }); !errors.Is(err, ErrEncrypted) {
		t.Errorf("Walk(locked pages) = %v", err)
	}
}

func TestEPUB(t *testing.T) {
	p := filepath.Join(t.TempDir(), "book.epub")
	xhtml := func(img string) []byte {
		return []byte(`<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><body>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="` + img + `"/></svg></body></html>`)
	}
	files := map[string][]byte{
		"mimetype":               []byte("application/epub+zip"),
		"META-INF/container.xml": []byte(`<container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`),
		"OEBPS/content.opf": []byte(`<package><manifest>
<item id="p1" href="text/p1.xhtml" media-type="application/xhtml+xml"/>
<item id="p2" href="text/p2.xhtml" media-type="application/xhtml+xml"/>
<item id="cover" href="images/cover%20page.png" media-type="image/png"/>
<item id="i1" href="images/a.jpg" media-type="image/jpeg"/>
<item id="i2" href="images/b.png" media-type="image/png"/>
</manifest><spine><itemref idref="cover"/><itemref idref="p1"/><itemref idref="p2"/></spine></package>`),
		"OEBPS/text/p1.xhtml":         xhtml("../images/b.png"),
		"OEBPS/text/p2.xhtml":         []byte(`<html><body><p>&nbsp;<img src="../images/a.jpg"></p></body></html>`),
		"OEBPS/images/cover page.png": page(t, 1, false),
		"OEBPS/images/a.jpg":          page(t, 3, true),
		"OEBPS/images/b.png":          page(t, 2, false),
	}
	writeZip(t, p, files, "mimetype", "META-INF/container.xml", "OEBPS/content.opf", "OEBPS/text/p1.xhtml",
		"OEBPS/text/p2.xhtml", "OEBPS/images/cover page.png", "OEBPS/images/a.jpg", "OEBPS/images/b.png")
	v, err := Open(context.Background(), p)
	if err != nil || v.Format != FormatEPUB {
		t.Fatalf("Open = %+v, %v", v, err)
	}
	if got := widths(t, v); !slices.Equal(got, []int{101, 102, 103}) {
		t.Errorf("widths = %v", got)
	}

	// A picture the spine names again is one page.
	opf := files["OEBPS/content.opf"]
	files["OEBPS/content.opf"] = bytes.Replace(opf, []byte(`<itemref idref="p2"/>`),
		[]byte(`<itemref idref="p2"/><itemref idref="i1"/><itemref idref="cover"/>`), 1)
	writeZip(t, p, files, "mimetype", "META-INF/container.xml", "OEBPS/content.opf", "OEBPS/text/p1.xhtml",
		"OEBPS/text/p2.xhtml", "OEBPS/images/cover page.png", "OEBPS/images/a.jpg", "OEBPS/images/b.png")
	if v, err = Open(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if got := widths(t, v); !slices.Equal(got, []int{101, 102, 103}) {
		t.Errorf("widths with pictures named again = %v", got)
	}
	files["OEBPS/content.opf"] = opf

	// A novel: text pages, one picture.
	files["OEBPS/text/p1.xhtml"] = []byte(`<html><body><p>Once upon a time</p></body></html>`)
	files["OEBPS/text/p2.xhtml"] = []byte(`<html><body><p>The end</p></body></html>`)
	writeZip(t, p, files, "mimetype", "META-INF/container.xml", "OEBPS/content.opf", "OEBPS/text/p1.xhtml",
		"OEBPS/text/p2.xhtml", "OEBPS/images/cover page.png")
	if _, err := Open(context.Background(), p); !errors.Is(err, ErrNotPictures) {
		t.Errorf("Open(novel) = %v", err)
	}

	// Locked with DRM.
	files["OEBPS/text/p1.xhtml"] = xhtml("../images/b.png")
	files["OEBPS/text/p2.xhtml"] = xhtml("../images/a.jpg")
	files["META-INF/encryption.xml"] = []byte(`<encryption><EncryptedData><CipherData><CipherReference URI="OEBPS/images/a.jpg"/></CipherData></EncryptedData></encryption>`)
	writeZip(t, p, files, "mimetype", "META-INF/container.xml", "META-INF/encryption.xml", "OEBPS/content.opf",
		"OEBPS/text/p1.xhtml", "OEBPS/text/p2.xhtml", "OEBPS/images/cover page.png", "OEBPS/images/a.jpg", "OEBPS/images/b.png")
	if _, err := Open(context.Background(), p); !errors.Is(err, ErrEncrypted) {
		t.Errorf("Open(DRM) = %v", err)
	}
}

func TestPDF(t *testing.T) {
	p := filepath.Join(t.TempDir(), "scan.pdf")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	imgs := []io.Reader{bytes.NewReader(page(t, 1, true)), bytes.NewReader(page(t, 2, false)), bytes.NewReader(page(t, 3, true))}
	if err := api.ImportImages(context.Background(), nil, f, imgs, nil, pdfConfig()); err != nil {
		t.Fatal(err)
	}
	f.Close()
	v, err := Open(context.Background(), p)
	if err != nil || v.Format != FormatPDF || v.Pages() != 3 {
		t.Fatalf("Open = %+v, %v", v, err)
	}
	if got := widths(t, v); !slices.Equal(got, []int{101, 102, 103}) {
		t.Errorf("widths = %v", got)
	}
	os.WriteFile(p, []byte("%PDF-1.7 not really"), 0o644)
	if _, err := Open(context.Background(), p); !errors.Is(err, ErrUnreadable) {
		t.Errorf("Open(broken) = %v", err)
	}
	// Too big to hold in memory, it is not read at all (a sparse file
	// takes no room on disk).
	if err := os.Truncate(p, maxPDF+1); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), p); !errors.Is(err, ErrPDFTooLarge) {
		t.Errorf("Open(huge) = %v", err)
	}
}

func TestBuildView(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	os.MkdirAll(src, 0o755)
	// A tall colour scan, scaled to fit; a small grey JPEG, kept as it is.
	big := image.NewRGBA(image.Rect(0, 0, 1500, 4000))
	for i := range big.Pix {
		big.Pix[i] = 200
	}
	big.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, big)
	os.WriteFile(filepath.Join(src, "1.png"), buf.Bytes(), 0o644)
	small := page(t, 5, true)
	os.WriteFile(filepath.Join(src, "2.jpg"), small, 0o644)

	v, err := Open(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	view := filepath.Join(dir, "view")
	os.MkdirAll(view, 0o755)
	os.WriteFile(filepath.Join(view, "stale.jpg"), []byte("old"), 0o644)
	var done int
	pages, err := BuildView(context.Background(), v, view, func(d, _ int) { done = d })
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 || pages[0] != (Page{750, 2000}) || pages[1] != (Page{105, 150}) || done != 2 {
		t.Fatalf("pages = %v, done %d", pages, done)
	}
	if read, err := ReadView(view); err != nil || len(read) != 2 || read[0] != pages[0] {
		t.Errorf("ReadView = %v, %v", read, err)
	}
	if data, _ := os.ReadFile(PagePath(view, 1)); !bytes.Equal(data, small) {
		t.Error("a small JPEG page was not kept as it is")
	}
	data, _ := os.ReadFile(PagePath(view, 0))
	if cfg, kind, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || kind != "jpeg" || cfg.Width != 750 {
		t.Errorf("page 1 = %s %d, %v", kind, cfg.Width, err)
	}
	if _, err := os.Stat(filepath.Join(view, "stale.jpg")); !os.IsNotExist(err) {
		t.Error("the old view was not replaced")
	}

	// A page that is not a picture fails the build and leaves the old view.
	os.WriteFile(filepath.Join(src, "3.png"), []byte("not a png"), 0o644)
	v, _ = Open(context.Background(), src)
	if _, err := BuildView(context.Background(), v, view, nil); !errors.Is(err, ErrUnreadable) {
		t.Errorf("BuildView(broken page) = %v", err)
	}
	if read, err := ReadView(view); err != nil || len(read) != 2 {
		t.Errorf("after a failed build, ReadView = %v, %v", read, err)
	}
	if _, err := os.Stat(view + ".new"); !os.IsNotExist(err) {
		t.Error("a failed build left its folder")
	}
}

// Sizes a made-up header gives cannot wrap the total back under the limit.
func TestAddUnpacked(t *testing.T) {
	total := addUnpacked(0, 1<<20)
	total = addUnpacked(total, 1<<63)
	total = addUnpacked(total, 1<<63)
	if total <= maxUnpacked {
		t.Errorf("total %d after two huge entries", total)
	}
	if got := addUnpacked(maxUnpacked-1, 1); got != maxUnpacked {
		t.Errorf("at the limit: %d", got)
	}
}

// A small JPEG padded out past its picture is not written whole into the
// view: it is made again at what such a picture takes.
func TestPaddedJPEGRemade(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	os.MkdirAll(src, 0o755)
	padded := append(page(t, 5, true), make([]byte, 500<<10)...)
	os.WriteFile(filepath.Join(src, "1.jpg"), padded, 0o644)
	v, err := Open(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	view := filepath.Join(dir, "view")
	if _, err := BuildView(context.Background(), v, view, nil); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(PagePath(view, 0))
	if err != nil || fi.Size() > 64<<10 {
		t.Fatalf("page kept padded: %v %v", fi, err)
	}
}
