import { useQueryClient } from '@tanstack/react-query';
import { copyText } from '@/lib/clipboard';
import { useState } from 'react';
import { $api, errorMessage, type AdminUser } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Pills } from '@/components/ui/pills';
import { formatWhen } from '@/lib/format';
import { GB, quotaOptions } from './quota';
import { HomeOnlyNote, useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';

type UserDialogProps = { user: AdminUser; onClose: () => void };

/** Change a friend's permissions and quota, or make a password reset link. */
export function UserDialog({ user, onClose }: UserDialogProps) {
  const [canWatchAnime, setCanWatchAnime] = useState(user.canWatchAnime);
  const [canUpload, setCanUpload] = useState(user.canUpload);
  const known = quotaOptions.some((o) => o.value === user.uploadQuotaBytes);
  const [quota, setQuota] = useState<number>(known ? user.uploadQuotaBytes : 20 * GB);
  const [copied, setCopied] = useState(false);
  const queryClient = useQueryClient();

  const save = $api.useMutation('put', '/admin/users/{id}/permissions', {
    onSuccess: async () => {
      await invalidatePaths(queryClient, '/admin/users');
      onClose();
    },
  });
  const reset = $api.useMutation('post', '/admin/users/{id}/password-reset');
  const { base, homeOnly } = useLinkBase();
  const resetLink = reset.data ? `${base}/reset/${reset.data.token}` : '';

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{user.displayName}</DialogTitle>
        </DialogHeader>
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({
              params: { path: { id: user.id } },
              body: { canWatchAnime, canUpload, uploadQuotaBytes: canUpload ? quota : 0 },
            });
          }}
        >
          <fieldset className="flex flex-col gap-3">
            <legend className="pb-3 font-medium">{m.perm_title()}</legend>
            <Label className="cursor-pointer gap-2.5 font-normal">
              <Checkbox checked disabled />
              {m.perm_download()}
            </Label>
            <Label className="cursor-pointer gap-2.5 font-normal">
              <Checkbox checked={canWatchAnime} onCheckedChange={setCanWatchAnime} />
              {m.perm_watch()}
            </Label>
            <Label className="cursor-pointer gap-2.5 font-normal">
              <Checkbox checked={canUpload} onCheckedChange={setCanUpload} />
              {m.perm_upload()}
            </Label>
          </fieldset>
          {canUpload && (
            <div className="flex flex-col gap-2">
              <span className="font-medium">{m.perm_quota()}</span>
              <Pills label={m.perm_quota()} options={quotaOptions} value={quota} onChange={setQuota} />
            </div>
          )}
          {save.isError && (
            <p role="alert" className="text-destructive">
              {errorMessage(save.error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={onClose}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? m.common_saving() : m.common_save()}
            </Button>
          </div>
        </form>

        <section className="flex flex-col gap-3 border-t border-border-soft pt-5">
          <h3 className="font-medium">{m.user_forgot()}</h3>
          {reset.data ? (
            <>
              <p className="text-muted-foreground">
                {m.user_reset_intro({ name: user.displayName, when: formatWhen(reset.data.expiresAt) })}
              </p>
              <Input
                readOnly
                value={resetLink}
                aria-label={m.user_reset_link()}
                onFocus={(e) => e.target.select()}
                className="bg-muted font-mono md:text-[13px]"
              />
              <HomeOnlyNote show={homeOnly} />
              <Button
                className="self-end"
                onClick={() => {
                  void copyText(resetLink).then(() => setCopied(true));
                }}
              >
                {copied ? m.common_copied() : m.common_copy_link()}
              </Button>
            </>
          ) : (
            <div className="flex items-center gap-3">
              <span className="flex-1 text-muted-foreground">{m.user_reset_explain()}</span>
              <Button
                variant="outline"
                disabled={reset.isPending}
                onClick={() => reset.mutate({ params: { path: { id: user.id } } })}
              >
                {m.user_reset_create()}
              </Button>
            </div>
          )}
          {reset.isError && (
            <p role="alert" className="text-destructive">
              {errorMessage(reset.error)}
            </p>
          )}
        </section>
      </DialogContent>
    </Dialog>
  );
}
