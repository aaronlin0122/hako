package tmdb

import "testing"

func TestImages(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	s2 := Match{Kind: TV, ID: 1, Season: 2}
	if imgs, err := c.Images(ctx, s2); imgs != nil || err != nil {
		t.Fatalf("without a key: %+v %v", imgs, err)
	}
	if err := c.SetKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}

	imgs, err := c.Images(ctx, s2)
	if err != nil {
		t.Fatal(err)
	}
	// A later season: only its own posters, best rated first.
	var files []string
	for _, p := range imgs.Posters {
		files = append(files, p.File)
	}
	if len(files) != 3 || files[0] != "/s2-zh.jpg" || files[1] != "/s2-ja.jpg" {
		t.Errorf("season 2 posters: %v", files)
	}
	if p, ok := imgs.DefaultPoster(); !ok || p.File != "/s2-ja.jpg" {
		t.Errorf("default poster: %+v", p)
	}
	// No text beats a logo; among equals, more votes.
	if b, ok := imgs.DefaultBackdrop(); !ok || b.File != "/plain-high.jpg" || b.Language != "" {
		t.Errorf("default backdrop: %+v", b)
	}

	// The first season also offers the show's posters; PNGs are left out.
	if imgs, err = c.Images(ctx, Match{Kind: TV, ID: 1, Season: 1}); err != nil {
		t.Fatal(err)
	}
	if len(imgs.Posters) != 2 || Has(imgs.Posters, "/weird.png") {
		t.Errorf("season 1 posters: %+v", imgs.Posters)
	}
	if p, ok := imgs.DefaultPoster(); !ok || p.File != "/show-ja.jpg" {
		t.Errorf("season 1 default: %+v", p)
	}

	if b, err := c.DownloadImage(ctx, "/s2-ja.jpg", PosterSize); err != nil || string(b) != "jpeg" {
		t.Errorf("download: %q %v", b, err)
	}
	if _, err := c.DownloadImage(ctx, "/../x.jpg", PosterSize); err == nil {
		t.Error("odd path downloaded")
	}
}
