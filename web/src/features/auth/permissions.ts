import type { Permissions } from '@/api/client';
import { m } from '@/paraglide/messages';

/** What a friend may do, one phrase each: 看動漫, 看漫畫, 瀏覽和下載資源, …; nothing for a kind they are kept out of. */
export function permissionParts(p: Permissions): string[] {
  const parts: string[] = [];
  if (p.anime !== 'none') parts.push(p.anime === 'download' ? m.perm_sum_anime_download() : m.perm_sum_anime_view());
  if (p.manga !== 'none') parts.push(p.manga === 'download' ? m.perm_sum_manga_download() : m.perm_sum_manga_view());
  if (p.music !== 'none') parts.push(p.music === 'download' ? m.perm_sum_music_download() : m.perm_sum_music_view());
  if (p.resources !== 'none') {
    parts.push(p.resources === 'download' ? m.perm_sum_resources_download() : m.perm_sum_resources_view());
  }
  if (p.r18) parts.push(m.perm_sum_r18());
  return parts;
}
