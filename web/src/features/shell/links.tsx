import { useQuery } from '@tanstack/react-query';
import { statusQuery } from '@/api/queries';
import { m } from '@/paraglide/messages';

/**
 * Where links made for others (invites, password resets, share links) start:
 * the public address once there is one, otherwise the address in use.
 */
export function useLinkBase(): { base: string; homeOnly: boolean } {
  const status = useQuery(statusQuery);
  const publicUrl = status.data?.publicUrl ?? '';
  return {
    base: publicUrl || window.location.origin,
    homeOnly: !publicUrl && status.data?.origin !== 'public',
  };
}

/** Says that a link only opens at home while there is no public address. */
export function HomeOnlyNote({ show }: { show: boolean }) {
  if (!show) return null;
  return <p className="text-[13px] text-subtle-foreground">{m.links_home_only()}</p>;
}
