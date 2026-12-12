import { m } from '@/paraglide/messages';

/** A volume by its number, 「第 3 卷」, or by its name when it has none. */
export function volumeLabel(v: { number: number; name: string }): string {
  return v.number > 0 ? m.manga_volume({ number: String(v.number) }) : v.name;
}

/** Where a reader is in a volume, 「第 12／180 頁」, counted from 1. */
export function pageLabel(page: number, pages: number): string {
  return m.manga_page_of({ page: Math.min(page + 1, pages), pages });
}
