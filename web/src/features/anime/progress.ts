import type { ShelfWork, WorkCard } from '@/api/client';
import { formatEpisode } from '@/lib/format';
import { m } from '@/paraglide/messages';

/** "12 集" or, while airing, "有 3 集，共 12 集". */
export function episodeSummary(w: WorkCard): string {
  if (w.total > 0 && w.available < w.total) return m.anime_episodes_airing({ available: w.available, total: w.total });
  return m.anime_episodes({ count: Math.max(w.available, w.total) });
}

/** The fraction of an episode watched, 0–1. */
export function watchedFraction(position: number, duration: number): number {
  return duration > 0 ? Math.min(1, position / duration) : 0;
}

/**
 * Whether position counts as finished, as the server counts it: in the last
 * 90 seconds, or the last tenth if that is shorter.
 */
export function finishedAt(position: number, duration: number): boolean {
  return duration > 0 && duration - position <= Math.min(duration * 0.1, 90);
}

/** "第 6 集 · 剩 15 分鐘" or "第 7 集 · 還沒看". */
export function continueLabel(number: number, position: number, duration: number): string {
  if (position <= 0 || duration <= 0) return m.anime_not_watched({ episode: formatEpisode(number) });
  return m.anime_minutes_left({
    episode: formatEpisode(number),
    minutes: Math.max(1, Math.round((duration - position) / 60)),
  });
}

/** How far the user is through a work on a shelf. */
export type WatchState = 'unwatched' | 'watching' | 'done';

export function watchState(w: ShelfWork): WatchState {
  if (w.available > 0 && w.watched >= w.available) return 'done';
  return w.started ? 'watching' : 'unwatched';
}
