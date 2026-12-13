import { errorMessage } from '@/api/client';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Pills } from '@/components/ui/pills';
import { useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';
import { CopyLink } from './ShareTable';

type PublicPanelProps = {
  isPublic: boolean;
  /** What follows /s/ in its public link, while it is public. */
  token?: string;
  /** For a series or a work, whether visitors may also save the files; absent for a resource, always saved. */
  canDownload?: boolean;
  pending: boolean;
  error: unknown;
  onChange: (next: { public: boolean; canDownload?: boolean }) => void;
};

/**
 * Whether something is public, for the admin to change: public, it has one
 * lasting link anyone with the address opens, shown to copy.
 */
export function PublicPanel({ isPublic, token, canDownload, pending, error, onChange }: PublicPanelProps) {
  const { base, homeOnly } = useLinkBase();
  const link = isPublic && token ? `${base}/s/${token}` : '';
  const work = canDownload !== undefined;
  const hint = !isPublic
    ? work
      ? m.share_public_private_hint()
      : m.resource_private_hint()
    : !work
      ? m.resource_public_hint()
      : canDownload
        ? m.share_public_hint_download()
        : m.share_public_hint_online();
  return (
    <section className="flex flex-col gap-3 rounded-2xl border border-border-soft p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-semibold">{m.resource_visibility()}</h2>
        <Pills
          label={m.resource_visibility()}
          options={[
            { value: 'private', label: m.resource_private() },
            { value: 'public', label: m.resource_public() },
          ]}
          value={isPublic ? 'public' : 'private'}
          onChange={(v) => !pending && onChange({ public: v === 'public', canDownload })}
        />
      </div>
      <p className="text-[13px] text-subtle-foreground">{hint}</p>
      {work && isPublic && (
        <Label className="cursor-pointer gap-2.5 font-normal">
          <Checkbox
            checked={canDownload}
            disabled={pending}
            onCheckedChange={(v) => onChange({ public: true, canDownload: v })}
          />
          {m.share_public_can_download()}
        </Label>
      )}
      {link && (
        <div className="flex gap-2">
          <Input
            readOnly
            value={link}
            aria-label={m.resource_public_link()}
            onFocus={(e) => e.target.select()}
            className="h-8 bg-muted font-mono md:text-[13px]"
          />
          <CopyLink token={token!} />
        </div>
      )}
      {link && homeOnly && <p className="text-[13px] text-subtle-foreground">{m.links_home_only()}</p>}
      {Boolean(error) && (
        <p role="alert" className="text-destructive">
          {errorMessage(error)}
        </p>
      )}
    </section>
  );
}
