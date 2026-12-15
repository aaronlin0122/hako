package picture

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encoded(t *testing.T, width, height int, c color.NRGBA, asPNG bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	var err error
	if asPNG {
		err = png.Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestShrink(t *testing.T) {
	red := color.NRGBA{200, 30, 30, 255}

	out, ok := Shrink(context.Background(), encoded(t, 1600, 1000, red, true), 400, 1<<20)
	if !ok {
		t.Fatal("a wide PNG was not shrunk")
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 400 || img.Bounds().Dy() != 250 {
		t.Fatalf("shrunk to %v", img.Bounds())
	}
	if r, g, _, _ := img.At(200, 125).RGBA(); r>>8 < 180 || g>>8 > 60 {
		t.Errorf("colour changed: %v", img.At(200, 125))
	}

	// A wide JPEG takes the YCbCr way, to the same colour.
	if out, ok := Shrink(context.Background(), encoded(t, 1600, 1000, red, false), 400, 1<<20); !ok {
		t.Error("a wide JPEG was not shrunk")
	} else if img, _ := jpeg.Decode(bytes.NewReader(out)); img == nil || img.Bounds().Dx() != 400 {
		t.Error("JPEG shrunk wrong")
	} else if r, g, _, _ := img.At(200, 125).RGBA(); r>>8 < 180 || g>>8 > 60 {
		t.Errorf("JPEG colour changed: %v", img.At(200, 125))
	}
	// Narrow enough and small enough: kept as it is.
	if _, ok := Shrink(context.Background(), encoded(t, 300, 200, red, false), 400, 1<<20); ok {
		t.Error("a small JPEG was re-encoded")
	}
	// Narrow but heavy: re-encoded at its size.
	if out, ok := Shrink(context.Background(), encoded(t, 300, 200, red, true), 400, 100); !ok {
		t.Error("a heavy image was kept")
	} else if img, _ := jpeg.Decode(bytes.NewReader(out)); img == nil || img.Bounds().Dx() != 300 {
		t.Errorf("heavy image re-encoded wrong")
	}
	// Transparency would turn black in a JPEG: a PNG keeps it.
	seeThrough := color.NRGBA{200, 30, 30, 100}
	if out, ok := Shrink(context.Background(), encoded(t, 1600, 1000, seeThrough, true), 400, 1<<20); !ok {
		t.Error("a wide transparent PNG was not shrunk")
	} else if img, err := png.Decode(bytes.NewReader(out)); err != nil || img.Bounds().Dx() != 400 {
		t.Errorf("transparent PNG shrunk wrong: %v", err)
	} else if c := color.NRGBAModel.Convert(img.At(200, 125)).(color.NRGBA); c.A < 95 || c.A > 105 || c.R < 190 || c.G > 40 {
		t.Errorf("transparent colour changed: %v", c)
	}
	// Narrow and transparent: a PNG at the same size is no smaller, kept.
	if _, ok := Shrink(context.Background(), encoded(t, 300, 200, seeThrough, true), 400, 100); ok {
		t.Error("a narrow transparent PNG was re-encoded")
	}
	if _, ok := Shrink(context.Background(), []byte("RIFF....WEBPVP8 not decodable here"), 400, 0); ok {
		t.Error("an unreadable image was shrunk")
	}
	// A small file claiming a huge size is refused before it is decoded.
	bomb := encoded(t, 1, 1, red, true)
	binary.BigEndian.PutUint32(bomb[16:], 60000) // IHDR width
	binary.BigEndian.PutUint32(bomb[20:], 60000) // IHDR height
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	if cfg, err := png.DecodeConfig(bytes.NewReader(bomb)); err != nil || cfg.Width != 60000 {
		t.Fatalf("test picture: %v %v", cfg, err)
	}
	if _, ok := Shrink(context.Background(), bomb, 400, 0); ok {
		t.Error("a 60000-pixel-square picture was decoded")
	}
	if !Huge(bytes.NewReader(bomb)) || Huge(bytes.NewReader(encoded(t, 1600, 1000, red, true))) {
		t.Error("Huge wrong")
	}
}

// A JPEG of more scans than any camera makes is not decoded: each scan
// walks the whole picture, and thousands take hours.
func TestShrinkRefusesManyScans(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	data := encoded(t, 1600, 1000, red, false)
	// A comment after the start holds the markers, as scans would.
	payload := bytes.Repeat([]byte{0xFF, 0xDA}, maxScans+1)
	seg := append([]byte{0xFF, 0xFE, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}, payload...)
	many := append(append(append([]byte{}, data[:2]...), seg...), data[2:]...)
	if _, ok := Shrink(context.Background(), many, 400, 1<<20); ok {
		t.Fatal("decoded a JPEG of too many scans")
	}
	if _, ok := Shrink(context.Background(), data, 400, 1<<20); !ok {
		t.Fatal("refused an ordinary JPEG")
	}
}

// A wait for a place to decode ends when the one asking goes.
func TestShrinkWaitEnds(t *testing.T) {
	for range cap(decoding) {
		decoding <- struct{}{}
	}
	defer func() {
		for range cap(decoding) {
			<-decoding
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := Shrink(ctx, encoded(t, 1600, 1000, color.NRGBA{0, 0, 255, 255}, false), 400, 1<<20); ok {
		t.Fatal("decoded with no place free")
	}
}
