import type { Category } from '@/api/client';
import { m } from '@/paraglide/messages';

export const categories: readonly { value: Category; label: string }[] = [
  { value: 'software', label: m.category_software() },
  { value: 'book', label: m.category_book() },
  { value: 'music', label: m.category_music() },
  { value: 'other', label: m.category_other() },
];

export function categoryLabel(c: Category): string {
  return categories.find((x) => x.value === c)?.label ?? '';
}

/** A resource's category, or 漫畫 for a manga upload, whose category means nothing. */
export function kindLabel(r: { category: Category; manga: boolean }): string {
  return r.manga ? m.nav_manga() : categoryLabel(r.category);
}
