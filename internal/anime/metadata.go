package anime

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"

	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/hant"
	"github.com/aaronlin0122/hako/internal/tmdb"
)

// Where a work's title, summary and episode titles come from.
const (
	// FromTMDB is Traditional Chinese written on TMDB.
	FromTMDB = "tmdb"
	// FromBangumi is Bangumi's text, its Chinese in Traditional characters:
	// TMDB has none for the work.
	FromBangumi = "bangumi"
	// FromBangumiNoKey is Bangumi's text because no TMDB key is set.
	FromBangumiNoKey = "bangumi_no_key"
)

// How often a work's text is read again: Bangumi adds episodes of a show
// on the air, and TMDB gains translations.
const (
	refreshEvery = 24 * time.Hour
	refreshPause = 2 * time.Second
	refreshCheck = time.Hour
)

type metadata struct {
	title, summary string
	// episodes maps Bangumi episode numbers to their text.
	episodes map[float64]episodeText
	match    *tmdb.Match
	from     string
	// stale is set when TMDB could not be asked: the text is Bangumi's only
	// for want of an answer, and match is unknown, not absent.
	stale bool
}

// episodeText is an episode's title and what happens in it.
type episodeText struct{ title, summary string }

// metadata takes TMDB's Traditional Chinese where it has some and
// Bangumi's text for the rest. known is the TMDB entry matched before, if
// any; without it TMDB is searched.
func (s *Service) metadata(ctx context.Context, subj *bangumi.Subject, eps []bangumi.Episode, known *tmdb.Match) metadata {
	md := metadata{title: subj.Title(), summary: hant.ConvertLines(subj.Summary), episodes: map[float64]episodeText{},
		from: FromBangumi}
	for i := range eps {
		// Bangumi's episode summaries are mostly the Japanese of the official site.
		md.episodes[eps[i].Ep] = episodeText{title: eps[i].Title(), summary: hant.Convert(tmdb.Chinese(eps[i].Desc))}
	}
	if !s.tmdb.Configured(ctx) {
		md.from = FromBangumiNoKey
		return md
	}
	var info *tmdb.Info
	var err error
	if known != nil {
		info, err = s.tmdb.Fetch(ctx, *known)
	} else {
		info, err = s.tmdb.Lookup(ctx, tmdb.Work{Name: subj.Name, NameCN: subj.NameCN, AirDate: subj.Date,
			Movie: subj.Platform == "剧场版"})
	}
	if err != nil {
		// Bangumi's text for now; the next refresh asks TMDB again.
		slog.Warn("tmdb lookup failed", "subject", subj.ID, "err", err)
		md.stale = true
		return md
	}
	if info == nil {
		return md
	}
	md.match = &info.Match
	if info.Title != "" {
		md.title, md.from = info.Title, FromTMDB
	}
	if info.Overview != "" {
		md.summary = info.Overview
	}
	for n, text := range md.episodes {
		e, ok := info.Episodes[int(n)]
		if !ok || n != math.Trunc(n) {
			continue
		}
		if e.Title != "" {
			text.title = e.Title
		}
		if e.Overview != "" {
			text.summary = e.Overview
		}
		md.episodes[n] = text
	}
	return md
}

// RefreshSoon has every work's text read again now, as after a TMDB key is
// set.
func (s *Service) RefreshSoon(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE works SET refreshed_at = 0`); err != nil {
		return err
	}
	select {
	case s.refreshNow <- struct{}{}:
	default:
	}
	return nil
}

// RunRefresh reads each work's text again from Bangumi and TMDB once a day,
// until ctx ends.
func (s *Service) RunRefresh(ctx context.Context) {
	for {
		s.refreshDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.refreshNow:
		case <-time.After(refreshCheck):
		}
	}
}

func (s *Service) refreshDue(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM works WHERE bangumi_id IS NOT NULL AND refreshed_at < ?
		ORDER BY refreshed_at`, time.Now().Add(-refreshEvery).Unix())
	if err != nil {
		slog.Warn("works not refreshed", "err", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for i, id := range ids {
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(refreshPause):
			}
		}
		if err := s.refreshWork(ctx, id); err != nil && ctx.Err() == nil {
			// Left due: the next round tries again.
			slog.Warn("work not refreshed", "work", id, "err", err)
		}
	}
}

func (s *Service) refreshWork(ctx context.Context, id int64) error {
	w, err := s.workByID(ctx, id)
	if errors.Is(err, ErrWorkNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	var subjectID int64
	if err := s.db.QueryRowContext(ctx, `SELECT bangumi_id FROM works WHERE id = ?`, id).Scan(&subjectID); err != nil {
		return err
	}
	subj, err := s.bgm.Subject(ctx, subjectID)
	if err != nil {
		return err
	}
	eps, err := s.bgm.Episodes(ctx, subjectID)
	if err != nil {
		return err
	}
	md := s.metadata(ctx, subj, eps, w.match)
	if md.stale {
		// Keep what the work shows; it stays due and the next round asks again.
		return errTMDBUnanswered
	}
	title := ""
	if !w.custom {
		title = md.title
	}
	if _, err := s.saveWork(ctx, id, subj, eps, md, title, w.custom, "", ""); errors.Is(err, ErrWorkNotFound) {
		return nil // removed meanwhile
	} else if err != nil {
		return err
	}
	s.updateImages(ctx, id, subj)
	_, err = s.db.ExecContext(ctx, `UPDATE works SET refreshed_at = ? WHERE id = ?`, time.Now().Unix(), id)
	return err
}

var errTMDBUnanswered = errors.New("tmdb did not answer")
