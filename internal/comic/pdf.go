package comic

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// pdfConfig reads a PDF as leniently as pdfcpu can: scans are often made
// by tools that bend the rules, and nothing is written back. It is
// stateless: pdfcpu otherwise keeps its settings in the user's config
// folder.
func pdfConfig() *model.Configuration {
	conf := model.NewStatelessConfiguration()
	conf.Offline = true
	conf.ValidationMode = model.ValidationRelaxed
	return conf
}

// maxPDF is the largest PDF read: pdfcpu holds the whole file in memory
// to find its pictures. Scans bigger than this come as ZIP or CBZ.
const maxPDF = 1 << 30

// openPDF opens a PDF small enough to read.
func openPDF(p string) (*os.File, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, ErrUnreadable
	}
	if fi, err := f.Stat(); err != nil || fi.Size() > maxPDF {
		f.Close()
		if err != nil {
			return nil, ErrUnreadable
		}
		return nil, ErrPDFTooLarge
	}
	return f, nil
}

// pdfPages counts a PDF's pages.
func pdfPages(ctx context.Context, p string) (n int, err error) {
	defer func() {
		if recover() != nil {
			n, err = 0, ErrUnreadable
		}
	}()
	f, err := openPDF(p)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err = api.PageCount(ctx, f, pdfConfig())
	if err != nil {
		if errors.Is(err, ctx.Err()) {
			return 0, err
		}
		return 0, pdfError(err)
	}
	return n, nil
}

// pdfError words what pdfcpu found wrong as one of ours: it asks for a
// password only for a PDF locked against reading.
func pdfError(err error) error {
	if strings.Contains(err.Error(), "password") {
		return ErrEncrypted
	}
	return ErrUnreadable
}

// pdfPictureTypes are the kinds of picture pdfcpu hands out that a page
// can be made from.
var pdfPictureTypes = map[string]bool{"jpg": true, "png": true, "tif": true}

// walkPDF passes on, for each page of a PDF of scans, the largest picture
// on it: the scan, not a logo or a mask beside it. A page with no picture
// on it, such as one of text alone, is passed over.
func walkPDF(ctx context.Context, p string, fn func(int, []byte) error) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrUnreadable
		}
	}()
	f, err := openPDF(p)
	if err != nil {
		return err
	}
	defer f.Close()
	page, size := 0, 0
	var best []byte
	flush := func() error {
		if best == nil {
			return nil
		}
		data := best
		best, size = nil, 0
		return fn(page-1, data)
	}
	var fnErr error
	err = api.ExtractImages(ctx, f, nil, func(img model.Image, _ bool, _ int) error {
		if img.PageNr != page {
			if fnErr = flush(); fnErr != nil {
				return fnErr
			}
			page = img.PageNr
		}
		if img.IsImgMask || img.Thumb || !pdfPictureTypes[img.FileType] {
			return nil
		}
		data, err := readPage(img)
		if err != nil {
			fnErr = err
			return err
		}
		// pdfcpu leaves the size out: the picture's own header has it.
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width*cfg.Height <= size {
			return nil
		}
		best, size = data, cfg.Width*cfg.Height
		return nil
	}, pdfConfig())
	switch {
	case fnErr != nil:
		return fnErr
	case err != nil && ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		var unsupported *api.UnsupportedResourceError
		if !errors.As(err, &unsupported) {
			return pdfError(err)
		}
	}
	return flush()
}
