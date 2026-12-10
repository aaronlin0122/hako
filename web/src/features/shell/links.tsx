import { useQuery } from '@tanstack/react-query';
import { statusQuery } from '@/api/queries';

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
  return (
    <p className="text-[13px] text-fg-subtle">
      還沒設定對外網址，這個連結只有在家中網路或 Tailscale 才打得開。可以到「後台 → 設定 → 網路與分享」設定。
    </p>
  );
}
