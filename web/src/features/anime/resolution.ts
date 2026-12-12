import { m } from '@/paraglide/messages';

const lineCounts = [2160, 1440, 1080, 720, 480, 360];

/**
 * Names a picture by its usual line count, reading a letterboxed 1920×800
 * film as 1080p and a 4:3 1440×1080 one as 1080p as well; "" below 360p or
 * before the file is probed.
 */
export function resolution(width: number, height: number): string {
  const lines = Math.max(height, (width * 9) / 16);
  const n = lineCounts.find((c) => lines >= c * 0.9);
  if (!n) return '';
  return n === 2160 ? m.anime_resolution_4k() : m.anime_resolution({ lines: n });
}
