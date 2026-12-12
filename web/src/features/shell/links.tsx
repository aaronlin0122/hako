import { useQuery } from '@tanstack/react-query';
import { statusQuery } from '@/api/queries';
import { Input } from '@/components/ui/input';
import { QrCode } from '@/components/ui/qr-code';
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

/**
 * A link made for someone else, shown once: the address to copy, a QR code
 * a phone at hand opens with its camera, and whether it only opens at home.
 */
export function LinkBox({ link, label, homeOnly }: { link: string; label: string; homeOnly: boolean }) {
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
      {homeOnly && <p className="text-[13px] text-subtle-foreground">{m.links_home_only()}</p>}
    </>
  );
}
