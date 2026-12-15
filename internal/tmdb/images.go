package tmdb

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
)

// ImageBaseURL serves TMDB's images, by size and file path.
const ImageBaseURL = "https://image.tmdb.org/t/p/"

// Sizes hako keeps: big enough for a retina poster column and a full-width
// backdrop.
const (
	PosterSize   = "w780"
	BackdropSize = "w1280"
)

// Image is a poster or backdrop on TMDB.
type Image struct {
	// File is TMDB's path for it, e.g. "/abc123.jpg".
	File string
	// Language is the ISO 639-1 code of the text on it; "" for none.
	Language string
	Rating   float64
	Votes    int
}

// Images are the posters and backdrops of a match, best rated first. For a
// show, the season's own posters come before the show's.
type Images struct {
	Posters   []Image
	Backdrops []Image
}

type imageList struct {
	Posters   []imageJSON `json:"posters"`
	Backdrops []imageJSON `json:"backdrops"`
}

type imageJSON struct {
	File     string  `json:"file_path"`
	Language *string `json:"iso_639_1"`
	Rating   float64 `json:"vote_average"`
	Votes    int     `json:"vote_count"`
}

// imageFile is a TMDB image path hako accepts: a JPEG, nothing else.
var imageFile = regexp.MustCompile(`^/[A-Za-z0-9_-]+\.jpg$`)

func toImages(list []imageJSON) []Image {
	out := []Image{}
	for _, i := range list {
		if !imageFile.MatchString(i.File) {
			continue
		}
		img := Image{File: i.File, Rating: i.Rating, Votes: i.Votes}
		if i.Language != nil {
			img.Language = *i.Language
		}
		out = append(out, img)
	}
	slices.SortStableFunc(out, func(a, b Image) int {
		return cmp.Or(cmp.Compare(b.Rating, a.Rating), cmp.Compare(b.Votes, a.Votes))
	})
	return out
}

// Images lists the posters and backdrops of m, or returns nil without a key.
func (c *Client) Images(ctx context.Context, m Match) (*Images, error) {
	key := c.key(ctx)
	if key == "" {
		return nil, nil
	}
	var main imageList
	path := "/" + m.Kind + "/" + strconv.FormatInt(m.ID, 10)
	if err := c.get(ctx, key, path+"/images", nil, &main); err != nil {
		return nil, err
	}
	imgs := &Images{Posters: toImages(main.Posters), Backdrops: toImages(main.Backdrops)}
	if m.Kind == TV {
		var season imageList
		if err := c.get(ctx, key, path+"/season/"+strconv.Itoa(m.Season)+"/images", nil, &season); err != nil {
			return nil, err
		}
		own := toImages(season.Posters)
		// A later season's show posters are the first season's art; the
		// first season's are its own, after those TMDB files under it.
		if m.Season == 1 {
			for _, p := range imgs.Posters {
				if !Has(own, p.File) {
					own = append(own, p)
				}
			}
		}
		imgs.Posters = own
	}
	return imgs, nil
}

// DefaultPoster is the best rated Japanese poster: the season's own where
// it has one. ok is false when there is none.
func (imgs *Images) DefaultPoster() (Image, bool) {
	for _, p := range imgs.Posters {
		if p.Language == "ja" {
			return p, true
		}
	}
	return Image{}, false
}

// DefaultBackdrop is the best rated backdrop without text, else the best
// rated of any. ok is false when there is none.
func (imgs *Images) DefaultBackdrop() (Image, bool) {
	for _, b := range imgs.Backdrops {
		if b.Language == "" {
			return b, true
		}
	}
	if len(imgs.Backdrops) > 0 {
		return imgs.Backdrops[0], true
	}
	return Image{}, false
}

// Has reports whether file is one of list.
func Has(list []Image, file string) bool {
	return slices.ContainsFunc(list, func(i Image) bool { return i.File == file })
}

// DownloadImage fetches an image at a size.
func (c *Client) DownloadImage(ctx context.Context, file, size string) ([]byte, error) {
	if !imageFile.MatchString(file) {
		return nil, fmt.Errorf("unexpected TMDB image %q", file)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.ImageBaseURL+size+file, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: GET %s: %s", ErrUnavailable, file, resp.Status)
	}
	// Over the limit is refused, not kept cut short as a broken picture.
	const maxImage = 20 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if len(data) > maxImage {
		return nil, fmt.Errorf("%w: GET %s: over %d bytes", ErrUnavailable, file, maxImage)
	}
	return data, nil
}
