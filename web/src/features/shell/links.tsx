import { useQuery } from '@tanstack/react-query';
import { statusQuery } from '@/api/queries';
import { Input } from '@/components/ui/input';
import { QrCode } from '@/components/ui/qr-code';
import { m } from '@/paraglide/messages';

/**
 * Where links made for others (invites, password resets, share links) start:
 * the public address once there is one; on this computer, its address on the
 * home network; otherwise the address in use.
 */
export function useLinkBase(): { base: string; reach: LinkReach } {
  const status = useQuery(statusQuery);
  const publicUrl = status.data?.publicUrl ?? '';
  const base = publicUrl || status.data?.homeUrl || window.location.origin;
  const reach: LinkReach =
    publicUrl || status.data?.origin === 'public'
      ? 'anywhere'
      : status.data?.origin === 'loopback' && !status.data.homeUrl
        ? 'thisPc'
        : 'home';
  return { base, reach };
}

/** Who a link made for others opens for. */
type LinkReach = 'anywhere' | 'home' | 'thisPc';

/**
 * A link made for someone else: the address to copy, a QR code
 * a phone at hand opens with its camera, and where it does not open.
 */
export function LinkBox({ link, label, reach }: { link: string; label: string; reach: LinkReach }) {
  return (
    <>
      <Input
        readOnly
        value={link}
        aria-label={label}
        onFocus={(e) => e.target.select()}
        className="bg-muted font-mono md:text-[13px]"
      />
      <div className="mx-auto">
        <QrCode text={link} label={m.links_qr()} />
      </div>
      <LinkReachNote reach={reach} />
    </>
  );
}

/** Where a link made for others does not open, when it does not open everywhere. */
export function LinkReachNote({ reach }: { reach: LinkReach }) {
  if (reach === 'anywhere') return null;
  return (
    <p className="text-[13px] text-subtle-foreground">
      {reach === 'home' ? m.links_home_only() : m.links_this_pc_only()}
    </p>
  );
}
