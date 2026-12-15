import type { Job } from '@/api/client';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

/** How far a job has got, in the units its kind counts: bytes placed, volumes, episodes or pages. */
export function jobProgress(kind: Job['kind'], reported: number, total: number): string {
  // A file that grew after it was measured goes past its total.
  const done = Math.min(reported, total);
  switch (kind) {
    case 'anime.import':
    case 'resource.import':
      return `${formatBytes(done)} / ${formatBytes(total)}`;
    case 'manga.import':
      return m.progress_volumes({ done, total });
    default:
      return m.progress_count({ done, total });
  }
}
