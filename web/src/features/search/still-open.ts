import type { User } from '@/api/client';
import { canUse, seesR18 } from '@/features/auth/guard';
import type { Hit } from './recent';

/**
 * Whether user may still open a kept result: one kept before their access
 * to its kind, or to what is R18, was taken away is no longer shown.
 */
export function stillOpen(hit: Hit, user: User): boolean {
  switch (hit.kind) {
    case 'work':
      return canUse(user, 'anime') && (!hit.poster.r18 || seesR18(user));
    case 'manga':
      return canUse(user, 'manga') && (!hit.cover.r18 || seesR18(user));
    case 'resource':
      return canUse(user, 'resources') && (!hit.r18 || seesR18(user));
  }
}
