import { Fragment } from 'react';
import type { Permissions } from '@/api/client';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Pills } from '@/components/ui/pills';
import { quotaOptions } from './quota';
import { m } from '@/paraglide/messages';

type Kind = 'anime' | 'manga' | 'music' | 'resources';
type Level = Permissions[Kind];

const kinds: { kind: Kind; name: () => string }[] = [
  { kind: 'anime', name: m.nav_anime },
  { kind: 'manga', name: m.nav_manga },
  { kind: 'music', name: m.nav_music },
  { kind: 'resources', name: m.nav_resources },
];

const levels: { value: Level; label: string }[] = [
  { value: 'none', label: m.perm_level_none() },
  { value: 'view', label: m.perm_level_view() },
  { value: 'download', label: m.perm_level_download() },
];

type Flag = 'r18' | 'canOrganize' | 'canTrash' | 'skipReview' | 'canShare';

/** What a role grants on a friend's own uploads, shown once they may upload. */
const uploadFlags: { flag: Flag; label: () => string }[] = [
  { flag: 'canOrganize', label: m.perm_organize },
  { flag: 'canTrash', label: m.perm_trash },
  { flag: 'skipReview', label: m.perm_skip_review },
  { flag: 'canShare', label: m.perm_share },
];

type PermissionFieldsProps = {
  value: Permissions;
  onChange: (p: Permissions) => void;
};

/**
 * What a role grants: for each kind 隱藏, 瀏覽 or 下載; R18; uploading, its
 * quota, and what its friends may do with their own uploads.
 */
export function PermissionFields({ value, onChange }: PermissionFieldsProps) {
  const set = (patch: Partial<Permissions>) => onChange({ ...value, ...patch });
  return (
    <>
      <fieldset className="flex flex-col gap-3">
        <legend className="pb-3 font-medium">{m.perm_title()}</legend>
        <div className="grid grid-cols-[auto_auto] justify-start items-center gap-x-4 gap-y-2.5">
          {kinds.map(({ kind, name }) => (
            <Fragment key={kind}>
              <span className="min-w-14">{name()}</span>
              <Pills label={name()} options={levels} value={value[kind]} onChange={(l) => set({ [kind]: l })} />
            </Fragment>
          ))}
        </div>
        <Label className="mt-2 cursor-pointer gap-2.5 font-normal">
          <Checkbox checked={value.r18} onCheckedChange={(r18) => set({ r18 })} />
          {m.perm_r18()}
        </Label>
        <Label className="cursor-pointer gap-2.5 font-normal">
          <Checkbox checked={value.canUpload} onCheckedChange={(canUpload) => set({ canUpload })} />
          {m.perm_upload()}
        </Label>
      </fieldset>
      {value.canUpload && (
        <div className="flex flex-col gap-3 border-l-2 border-border-soft pl-4">
          <div className="flex flex-col gap-2">
            <span className="font-medium">{m.perm_quota()}</span>
            <Pills
              label={m.perm_quota()}
              options={quotaOptions}
              value={value.uploadQuotaBytes}
              onChange={(uploadQuotaBytes) => set({ uploadQuotaBytes })}
            />
          </div>
          <span className="font-medium">{m.perm_own_uploads()}</span>
          {uploadFlags.map(({ flag, label }) => (
            <Label key={flag} className="cursor-pointer gap-2.5 font-normal">
              <Checkbox checked={value[flag]} onCheckedChange={(on) => set({ [flag]: on })} />
              {label()}
            </Label>
          ))}
        </div>
      )}
    </>
  );
}
