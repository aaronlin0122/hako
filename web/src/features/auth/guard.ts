import type { QueryClient } from '@tanstack/react-query';
import { redirect } from '@tanstack/react-router';
import type { User } from '@/api/client';
import { meQuery, statusQuery } from '@/api/queries';

/**
 * For routes behind login: sends the visitor to setup or login when needed,
 * otherwise returns who they are and where they connect from.
 */
export async function requireLogin(queryClient: QueryClient, href: string) {
  const status = await queryClient.ensureQueryData(statusQuery);
  if (status.setupRequired) throw redirect({ to: '/setup' });
  const user = await queryClient.ensureQueryData(meQuery);
  if (!user) throw redirect({ to: '/login', search: { redirect: href } });
  return { user, origin: status.origin };
}

type Kind = 'anime' | 'manga' | 'resources';

/** Whether this user may use a kind of content online; the admin always may. */
export function canUse(user: User, kind: Kind): boolean {
  return user.role === 'admin' || user.permissions[kind] !== 'none';
}

/** Whether this user may see what is marked R18; the admin always may. */
export function seesR18(user: User): boolean {
  return user.role === 'admin' || user.permissions.r18;
}

/** Whether this user may upload resources for review; the admin always may. */
export function canUpload(user: User): boolean {
  return user.role === 'admin' || user.permissions.canUpload;
}

/** Where a user starts: the anime area, else the manga, else the resources, else their uploads, else their account. */
export function startPage(user: User): '/' | '/manga' | '/resources' | '/resources/mine' | '/account' {
  if (canUse(user, 'anime')) return '/';
  if (canUse(user, 'manga')) return '/manga';
  if (canUse(user, 'resources')) return '/resources';
  return canUpload(user) ? '/resources/mine' : '/account';
}
