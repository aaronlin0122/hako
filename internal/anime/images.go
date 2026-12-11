package anime

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/tmdb"
)

// ErrImageNotOffered means a chosen poster or backdrop is not one TMDB has
// for the work.
var ErrImageNotOffered = apperr.New(apperr.Invalid, "image_not_offered")

// WorkImages are the posters and backdrops a work can show, and which it
// shows.
type WorkImages struct {
	// Posters and Backdrops are TMDB's, best rated first; empty without a
	// TMDB key or match.
	Posters, Backdrops []tmdb.Image
	// BangumiPoster is the address of Bangumi's cover, for the admin to
	// compare; "" when Bangumi has none or could not be reached.
	BangumiPoster string
	// Poster is "" for Bangumi's; Backdrop is "" for none.
	Poster, Backdrop string
	// Custom is true when the admin chose them, which refreshes keep.
	Custom bool
}

type workImageState struct {
	bangumiID        int64
	match            *tmdb.Match
	poster, backdrop string
	hasPoster        bool
	custom           bool
}

func (s *Service) imageState(ctx context.Context, id int64) (*workImageState, error) {
	var st workImageState
	var kind string
	var tmdbID int64
	var season int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(bangumi_id, 0), tmdb_kind, tmdb_id, tmdb_season,
		poster_file, backdrop_file, has_poster, custom_images FROM works WHERE id = ?`, id).
		Scan(&st.bangumiID, &kind, &tmdbID, &season, &st.poster, &st.backdrop, &st.hasPoster, &st.custom)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkNotFound
	}
	if err != nil {
		return nil, err
	}
	if tmdbID != 0 {
		st.match = &tmdb.Match{Kind: kind, ID: tmdbID, Season: season}
	}
	return &st, nil
}

// updateImages shows TMDB's best rated Japanese poster and best backdrop,
// unless the admin chose others. Without a TMDB poster the work keeps
// Bangumi's. Failures are logged: a work without images still plays.
func (s *Service) updateImages(ctx context.Context, id int64, subj *bangumi.Subject) {
	st, err := s.imageState(ctx, id)
	if err != nil || st.custom {
		return
	}
	poster, backdrop := "", ""
	if st.match != nil {
		imgs, err := s.tmdb.Images(ctx, *st.match)
		if err != nil {
			slog.Warn("tmdb images not listed", "work", id, "err", err)
			poster, backdrop = st.poster, st.backdrop
		} else if imgs != nil {
			if p, ok := imgs.DefaultPoster(); ok {
				poster = p.File
			}
			if b, ok := imgs.DefaultBackdrop(); ok {
				backdrop = b.File
			}
		}
	}
	if err := s.setImages(ctx, id, st, subj, poster, backdrop, false); err != nil {
		slog.Warn("work images not saved", "work", id, "err", err)
	}
}

// setImages downloads what changed and records the choice.
func (s *Service) setImages(ctx context.Context, id int64, st *workImageState, subj *bangumi.Subject,
	poster, backdrop string, custom bool) error {
	changed := false
	if poster != st.poster || !st.hasPoster {
		var data []byte
		var err error
		if poster != "" {
			data, err = s.tmdb.DownloadImage(ctx, poster, tmdb.PosterSize)
		} else {
			data, err = s.bangumiPoster(ctx, subj)
		}
		switch {
		case err != nil:
			return err
		case data != nil:
			if err := atomicfile.Write(s.posterPath(id), data); err != nil {
				return err
			}
			st.hasPoster, changed = true, true
		}
	}
	if backdrop != st.backdrop {
		if backdrop != "" {
			data, err := s.tmdb.DownloadImage(ctx, backdrop, tmdb.BackdropSize)
			if err != nil {
				return err
			}
			if err := atomicfile.Write(s.backdropPath(id), data); err != nil {
				return err
			}
		} else if err := os.Remove(s.backdropPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		changed = true
	}
	imagesAt := sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: changed}
	_, err := s.db.ExecContext(ctx, `UPDATE works SET poster_file = ?, backdrop_file = ?, has_poster = ?,
		custom_images = ?, images_at = coalesce(?, images_at) WHERE id = ?`,
		poster, backdrop, st.hasPoster, custom, imagesAt, id)
	return err
}

// bangumiPosterURL is the address of the subject's cover; "" when it has
// none.
func bangumiPosterURL(subj *bangumi.Subject) string {
	if subj == nil {
		return ""
	}
	if subj.Images.Medium != "" {
		return subj.Images.Medium
	}
	return subj.Images.Large
}

// bangumiPoster is the subject's cover; nil when it has none.
func (s *Service) bangumiPoster(ctx context.Context, subj *bangumi.Subject) ([]byte, error) {
	src := bangumiPosterURL(subj)
	if src == "" {
		return nil, nil
	}
	return s.bgm.Image(ctx, src)
}

// Images lists what a work can show, for the admin to choose from.
func (s *Service) Images(ctx context.Context, id int64) (*WorkImages, error) {
	st, err := s.imageState(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &WorkImages{Posters: []tmdb.Image{}, Backdrops: []tmdb.Image{}, Poster: st.poster,
		Backdrop: st.backdrop, Custom: st.custom}
	if st.bangumiID != 0 {
		// Only a picture to compare with: the dialog still works without it.
		if subj, err := s.bgm.Subject(ctx, st.bangumiID); err != nil {
			slog.Warn("bangumi cover not looked up", "work", id, "err", err)
		} else {
			out.BangumiPoster = bangumiPosterURL(subj)
		}
	}
	if st.match == nil {
		return out, nil
	}
	imgs, err := s.tmdb.Images(ctx, *st.match)
	if err != nil {
		return nil, err
	}
	if imgs != nil {
		out.Posters, out.Backdrops = imgs.Posters, imgs.Backdrops
	}
	return out, nil
}

// ChooseImages shows the poster and backdrop the admin picked from Images
// ("" poster: Bangumi's; "" backdrop: none) and keeps them through
// refreshes.
func (s *Service) ChooseImages(ctx context.Context, id int64, poster, backdrop string) error {
	offered, err := s.Images(ctx, id)
	if err != nil {
		return err
	}
	if (poster != "" && !tmdb.Has(offered.Posters, poster)) || (backdrop != "" && !tmdb.Has(offered.Backdrops, backdrop)) {
		return ErrImageNotOffered
	}
	st, err := s.imageState(ctx, id)
	if err != nil {
		return err
	}
	var subj *bangumi.Subject
	if poster == "" && st.poster != "" && st.bangumiID != 0 {
		if subj, err = s.bgm.Subject(ctx, st.bangumiID); err != nil {
			return err
		}
	}
	if err := s.setImages(ctx, id, st, subj, poster, backdrop, true); err != nil {
		return fmt.Errorf("%w: %v", tmdb.ErrUnavailable, err)
	}
	return nil
}

// DefaultImages goes back to the images hako picks itself.
func (s *Service) DefaultImages(ctx context.Context, id int64) error {
	st, err := s.imageState(ctx, id)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE works SET custom_images = 0 WHERE id = ?`, id); err != nil {
		return err
	}
	var subj *bangumi.Subject
	if st.bangumiID != 0 {
		if subj, err = s.bgm.Subject(ctx, st.bangumiID); err != nil {
			return err
		}
	}
	s.updateImages(ctx, id, subj)
	return nil
}

func (s *Service) backdropPath(workID int64) string {
	return filepath.Join(s.backdropDir, strconv.FormatInt(workID, 10)+".jpg")
}

// BackdropFile returns the cached backdrop's path, or ErrWorkNotFound.
func (s *Service) BackdropFile(ctx context.Context, workID int64) (string, error) {
	var file string
	err := s.db.QueryRowContext(ctx, `SELECT backdrop_file FROM works WHERE id = ?`, workID).Scan(&file)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && file == "") {
		return "", ErrWorkNotFound
	}
	return s.backdropPath(workID), err
}
