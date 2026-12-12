import { m } from '@/paraglide/messages';

/**
 * Where a page that could not load sends the reader: a resource page back to
 * the resources, where the next one is, and an episode to its work, unless
 * the work itself is gone; any other page home.
 */
export function wayBack(pathname: string, error: unknown): { href: string; label: string } {
  if (pathname.startsWith('/resources/')) return { href: '/resources', label: m.not_found_resources() };
  const workGone = typeof error === 'object' && error !== null && 'code' in error && error.code === 'work_not_found';
  const work = workGone ? undefined : /^\/watch\/(\d+)\//.exec(pathname)?.[1];
  if (work) return { href: `/works/${work}`, label: m.player_back_to_work() };
  return { href: '/', label: m.not_found_home() };
}
