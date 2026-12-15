import type { Category } from '@/api/client';

/** A search result: a work, a manga series or a resource, as the list shows it; those kept before R18 was marked are not. */
export type Hit =
  | {
      kind: 'work';
      id: number;
      title: string;
      sub: string;
      poster: { hasPoster: boolean; version: number; r18?: boolean };
    }
  | {
      kind: 'manga';
      id: number;
      title: string;
      sub: string;
      cover: { hasCover: boolean; version: number; r18: boolean };
    }
  // Results kept before the cover was shown have neither cover nor category.
  | {
      kind: 'resource';
      id: number;
      title: string;
      sub: string;
      cover?: string | undefined;
      category?: Category;
      r18?: boolean;
    };

const KEY = 'hako.search.recent';
// Whose they are: a login that ran out, or was ended elsewhere, leaves them.
const OWNER = 'hako.search.recent.user';
const CATEGORIES: Category[] = ['software', 'book', 'music', 'other'];
const KEPT = 5;

/** The results last opened from search, newest first, kept in this browser. */
export function recentHits(): Hit[] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]');
    return Array.isArray(v) ? (v as Hit[]).filter(isHit).slice(0, KEPT) : [];
  } catch {
    // Storage can be off (private windows) or hold something else.
    return [];
  }
}

/** Puts a result at the top of the recent ones. */
export function rememberHit(hit: Hit) {
  const rest = recentHits().filter((h) => h.kind !== hit.kind || h.id !== hit.id);
  try {
    localStorage.setItem(KEY, JSON.stringify([hit, ...rest].slice(0, KEPT)));
  } catch {
    // Not kept: search still works.
  }
}

function isHit(v: unknown): v is Hit {
  if (typeof v !== 'object' || v === null) return false;
  const h = v as Record<string, unknown>;
  return (
    (h.kind === 'work' || h.kind === 'manga' || h.kind === 'resource') &&
    typeof h.id === 'number' &&
    typeof h.title === 'string' &&
    typeof h.sub === 'string' &&
    (h.kind === 'resource'
      ? (h.cover === undefined || typeof h.cover === 'string') &&
        (h.category === undefined || (CATEGORIES as unknown[]).includes(h.category))
      : h.kind === 'manga'
        ? typeof h.cover === 'object' && h.cover !== null
        : typeof h.poster === 'object' && h.poster !== null)
  );
}

/**
 * Keeps the recent results only for who made them: someone else logging in
 * on this browser starts without them, R18 titles they may not see included.
 */
export function keepRecentHitsFor(userId: number) {
  try {
    if (localStorage.getItem(OWNER) === String(userId)) return;
    localStorage.removeItem(KEY);
    localStorage.setItem(OWNER, String(userId));
  } catch {
    // Storage off: nothing was kept.
  }
}

/** Forgets the recent results, when someone logs out of a shared browser. */
export function forgetRecentHits() {
  try {
    localStorage.removeItem(KEY);
  } catch {
    // Nothing kept to forget.
  }
}
