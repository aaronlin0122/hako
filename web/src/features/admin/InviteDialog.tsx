import { useQueryClient } from '@tanstack/react-query';
import { copyText } from '@/lib/clipboard';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog } from '@/components/ui/dialog';
import { Field } from '@/components/ui/field';
import { Pills } from '@/components/ui/pills';
import { GB, quotaOptions } from './quota';
import { HomeOnlyNote, useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';

type InviteDialogProps = { open: boolean; onClose: () => void };

/** Choose permissions, then show the one-time invite link. */
export function InviteDialog({ open, onClose }: InviteDialogProps) {
  const [note, setNote] = useState('');
  const [canWatchAnime, setCanWatchAnime] = useState(true);
  const [canUpload, setCanUpload] = useState(false);
  const [quota, setQuota] = useState<number>(20 * GB);
  const [copied, setCopied] = useState(false);
  const queryClient = useQueryClient();

  const create = $api.useMutation('post', '/admin/invites', {
    onSuccess: () => invalidatePaths(queryClient, '/admin/invites'),
  });

  const close = () => {
    onClose();
    create.reset();
    setNote('');
    setCanWatchAnime(true);
    setCanUpload(false);
    setQuota(20 * GB);
    setCopied(false);
  };

  const { base, homeOnly } = useLinkBase();
  const link = create.data ? `${base}/invite/${create.data.token}` : '';

  const copy = async () => {
    await copyText(link);
    setCopied(true);
  };

  return (
    <Dialog open={open} onClose={close} title={create.data ? m.invite_link() : m.users_invite()}>
      {create.data ? (
        <>
          <p className="text-muted-foreground">{m.invite_link_intro()}</p>
          <input
            readOnly
            value={link}
            aria-label={m.invite_link()}
            onFocus={(e) => e.target.select()}
            className="h-11 rounded-lg border border-border bg-muted px-3 font-mono text-[13px]"
          />
          <HomeOnlyNote show={homeOnly} />
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={close}>
              {m.common_done()}
            </Button>
            <Button onClick={() => void copy()}>{copied ? m.common_copied() : m.common_copy_link()}</Button>
          </div>
        </>
      ) : (
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate({
              body: {
                note: note.trim(),
                permissions: { canWatchAnime, canUpload, uploadQuotaBytes: canUpload ? quota : 0 },
              },
            });
          }}
        >
          <Field
            label={m.invite_note()}
            hint={m.invite_note_hint()}
            maxLength={40}
            value={note}
            onValueChange={setNote}
          />
          <fieldset className="flex flex-col gap-3">
            <legend className="pb-3 font-medium">{m.perm_title()}</legend>
            <Checkbox checked disabled>
              {m.perm_download()}
            </Checkbox>
            <Checkbox checked={canWatchAnime} onCheckedChange={setCanWatchAnime}>
              {m.perm_watch()}
            </Checkbox>
            <Checkbox checked={canUpload} onCheckedChange={setCanUpload}>
              {m.perm_upload()}
            </Checkbox>
          </fieldset>
          {canUpload && (
            <div className="flex flex-col gap-2">
              <span className="font-medium">{m.perm_quota()}</span>
              <Pills label={m.perm_quota()} options={quotaOptions} value={quota} onChange={setQuota} />
            </div>
          )}
          {create.isError && (
            <p role="alert" className="text-primary">
              {errorMessage(create.error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={close}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {create.isPending ? m.common_creating() : m.invite_create_link()}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
