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

/** Whether the anime area is open to this user. */
export function canWatchAnime(user: User): boolean {
  return user.role === 'admin' || user.canWatchAnime;
}
