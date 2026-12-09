import type { WorkCard } from '@/api/client';
import { formatEpisode } from '@/lib/format';

/** "12 集" or, while airing, "有 3 集，共 12 集". */
export function episodeSummary(w: WorkCard): string {
  if (w.total > 0 && w.available < w.total) return `有 ${w.available} 集，共 ${w.total} 集`;
  return `${Math.max(w.available, w.total)} 集`;
}

/** The fraction of an episode watched, 0–1. */
export function watchedFraction(position: number, duration: number): number {
  return duration > 0 ? Math.min(1, position / duration) : 0;
}

/** "第 6 集 · 剩 15 分鐘" or "第 7 集 · 還沒看". */
export function continueLabel(number: number, position: number, duration: number): string {
  if (position <= 0 || duration <= 0) return `${formatEpisode(number)} · 還沒看`;
  return `${formatEpisode(number)} · 剩 ${Math.max(1, Math.round((duration - position) / 60))} 分鐘`;
}
