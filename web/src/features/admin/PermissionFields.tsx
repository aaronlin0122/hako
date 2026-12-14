import { Download, Eye } from 'lucide-react';
import { Fragment, type ReactNode } from 'react';
import type { Permissions } from '@/api/client';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Pills } from '@/components/ui/pills';
import { Toggle, toggleVariants } from '@/components/ui/toggle';
import { cn } from 'cn';
import { quotaOptions } from './quota';
import { m } from '@/paraglide/messages';

type Kind = 'anime' | 'manga' | 'resources';

const kinds: { kind: Kind; name: () => string; view: () => string; download: () => string }[] = [
  { kind: 'anime', name: m.nav_anime, view: m.perm_anime_view, download: m.perm_anime_download },
  { kind: 'manga', name: m.nav_manga, view: m.perm_manga_view, download: m.perm_manga_download },
  { kind: 'resources', name: m.nav_resources, view: m.perm_resources_view, download: m.perm_resources_download },
];

type PermissionFieldsProps = {
  value: Permissions;
  onChange: (p: Permissions) => void;
  /** Shown under the quota: what the friend already uses. */
  quotaNote?: string;
};

/**
 * A friend's permissions: for each kind an eye (use it on the site) and an
 * arrow (download its files), lit when on; R18; uploading and its quota.
 * The arrow needs the eye: lighting it lights the eye, putting out the eye
 * puts it out.
 */
export function PermissionFields({ value, onChange, quotaNote }: PermissionFieldsProps) {
  return (
    <>
      <fieldset className="flex flex-col gap-3">
        <legend className="pb-3 font-medium">{m.perm_title()}</legend>
        <div className="grid grid-cols-[auto_auto_auto] items-center justify-start gap-x-2 gap-y-2.5">
          {kinds.map(({ kind, name, view, download }) => (
            <Fragment key={kind}>
              <span className="min-w-14 pr-2">{name()}</span>
              <IconToggle
                label={view()}
                pressed={value[kind] !== 'none'}
                onPressedChange={(on) => onChange({ ...value, [kind]: on ? 'view' : 'none' })}
              >
                <Eye />
              </IconToggle>
              <IconToggle
                label={download()}
                pressed={value[kind] === 'download'}
                onPressedChange={(on) => onChange({ ...value, [kind]: on ? 'download' : 'view' })}
              >
                <Download />
              </IconToggle>
            </Fragment>
          ))}
          <span className="min-w-14 pr-2">{m.perm_r18_name()}</span>
          <IconToggle label={m.perm_r18()} pressed={value.r18} onPressedChange={(r18) => onChange({ ...value, r18 })}>
            <Eye />
          </IconToggle>
        </div>
        <Label className="mt-2 cursor-pointer gap-2.5 font-normal">
          <Checkbox checked={value.canUpload} onCheckedChange={(canUpload) => onChange({ ...value, canUpload })} />
          {m.perm_upload()}
        </Label>
      </fieldset>
      {value.canUpload && (
        <div className="flex flex-col gap-2">
          <span className="font-medium">{m.perm_quota()}</span>
          <Pills
            label={m.perm_quota()}
            options={quotaOptions}
            value={value.uploadQuotaBytes}
            onChange={(uploadQuotaBytes) => onChange({ ...value, uploadQuotaBytes })}
          />
          {quotaNote && <p className="text-[13px] text-subtle-foreground">{quotaNote}</p>}
        </div>
      )}
    </>
  );
}

type IconToggleProps = {
  label: string;
  pressed: boolean;
  onPressedChange: (pressed: boolean) => void;
  children: ReactNode;
};

/** A round toggle showing only an icon; label is its name and its tooltip. */
function IconToggle({ label, pressed, onPressedChange, children }: IconToggleProps) {
  return (
    <Toggle
      aria-label={label}
      title={label}
      pressed={pressed}
      onPressedChange={onPressedChange}
      className={cn(toggleVariants(), 'size-9 px-0 pointer-coarse:size-tap')}
    >
      {children}
    </Toggle>
  );
}
