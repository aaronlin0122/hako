package anime

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// HideFromContinue takes a work out of the user's continue watching until
// they watch it again. Their progress stays.
func (s *Service) HideFromContinue(ctx context.Context, userID, workID int64) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE id = ?)`, workID).
		Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrWorkNotFound
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO continue_hidden (user_id, work_id, hidden_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id, work_id) DO UPDATE SET hidden_at = excluded.hidden_at`,
		userID, workID, time.Now().UnixMilli())
	return err
}

// atEnd reports whether position is in the last 90 seconds of an episode
// (its last tenth, if that is shorter), where the ending credits usually
// are.
func atEnd(position, duration float64) bool {
	return duration > 0 && duration-position <= min(duration*0.1, 90)
}

// SaveProgress records how far userID got. An episode is finished once
// played to its end, and stays so when watched again: played again and
// stopped earlier, only the place to go on from moves.
func (s *Service) SaveProgress(ctx context.Context, userID, episodeID int64, position, duration float64) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM episodes WHERE id = ? AND path IS NOT NULL)`,
		episodeID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrEpisodeNotFound
	}
	position = max(0, min(position, duration))
	_, err := s.db.ExecContext(ctx, `INSERT INTO watch_progress
		(user_id, episode_id, position_seconds, duration_seconds, finished, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, episode_id) DO UPDATE SET position_seconds = excluded.position_seconds,
			duration_seconds = excluded.duration_seconds, finished = max(finished, excluded.finished),
			updated_at = excluded.updated_at`,
		userID, episodeID, position, duration, atEnd(position, duration), time.Now().UnixMilli())
	return err
}

// MarkWatched marks an episode watched, or not yet watched, without
// playing it. With earlier, the work's episodes before it that have a file
// are marked too, for a show partly seen elsewhere.
func (s *Service) MarkWatched(ctx context.Context, userID, episodeID int64, watched, earlier bool) error {
	var workID int64
	var number float64
	err := s.db.QueryRowContext(ctx, `SELECT work_id, number FROM episodes WHERE id = ? AND path IS NOT NULL`, episodeID).
		Scan(&workID, &number)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEpisodeNotFound
	}
	if err != nil {
		return err
	}
	which := `id = ?`
	args := []any{episodeID}
	if earlier {
		which = `work_id = ? AND number <= ? AND path IS NOT NULL`
		args = []any{workID, number}
	}
	if !watched {
		_, err = s.db.ExecContext(ctx, `DELETE FROM watch_progress WHERE user_id = ? AND episode_id IN
			(SELECT id FROM episodes WHERE `+which+`)`, append([]any{userID}, args...)...)
		return err
	}
	// Watched to the end: the player starts it over, and the next episode
	// is the one to continue with. The episode asked for is saved last, so
	// it is the latest in the work.
	mark := func(which string, at int64, args ...any) error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO watch_progress
			(user_id, episode_id, position_seconds, duration_seconds, finished, updated_at)
			SELECT ?, id, duration_seconds, duration_seconds, 1, ? FROM episodes WHERE `+which+`
			ON CONFLICT (user_id, episode_id) DO UPDATE SET position_seconds = excluded.duration_seconds,
				duration_seconds = excluded.duration_seconds, finished = 1, updated_at = excluded.updated_at`,
			append([]any{userID, at}, args...)...)
		return err
	}
	now := time.Now().UnixMilli()
	if earlier {
		if err := mark(which, now-1, args...); err != nil {
			return err
		}
	}
	return mark(`id = ?`, now, episodeID)
}
