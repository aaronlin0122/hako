import { useQueryClient } from '@tanstack/react-query';
import { copyLabel, useCopy } from '@/lib/clipboard';
import { useState } from 'react';
import { useArmed } from '@/lib/use-armed';
import { $api, errorMessage, type AdminUser, type Permissions } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { formatBytes, formatWhen } from '@/lib/format';
import { PermissionFields } from './PermissionFields';
import { GB, quotaOptions } from './quota';
import { LinkBox, useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';

type UserDialogProps = { user: AdminUser; onClose: () => void };

/** Change a friend's permissions and quota, or make a password reset link. */
export function UserDialog({ user, onClose }: UserDialogProps) {
  const [permissions, setPermissions] = useState<Permissions>(() => {
    const p = user.permissions;
    const known = p.canUpload && quotaOptions.some((o) => o.value === p.uploadQuotaBytes);
    return { ...p, uploadQuotaBytes: known ? p.uploadQuotaBytes : 20 * GB };
  });
  const copied = useCopy();
  const queryClient = useQueryClient();

  const save = $api.useMutation('put', '/admin/users/{id}/permissions', {
    onSuccess: async () => {
      await invalidatePaths(queryClient, '/admin/users');
      onClose();
    },
  });
  const reset = $api.useMutation('post', '/admin/users/{id}/password-reset');
  // Passkeys cannot be put back, and a friend who only ever used them may
  // not know their password: a second tap confirms.
  const [confirmingRemove, setConfirmingRemove] = useArmed<true>();
  const removePasskeys = $api.useMutation('delete', '/admin/users/{id}/passkeys', {
    onSuccess: () => invalidatePaths(queryClient, '/admin/users'),
  });
  const { base, reach } = useLinkBase();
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
              body: { ...permissions, uploadQuotaBytes: permissions.canUpload ? permissions.uploadQuotaBytes : 0 },
            });
          }}
        >
          <PermissionFields
            value={permissions}
            onChange={setPermissions}
            quotaNote={m.perm_quota_used({ size: formatBytes(user.uploadedBytes) })}
          />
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
              <LinkBox link={resetLink} label={m.user_reset_link()} reach={reach} />
              <Button
                className="self-end"
                onClick={() => {
                  copied.copy(resetLink);
                }}
              >
                {copyLabel(copied.state, m.common_copy_link())}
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

        {/* Whoever took over an account may have added a passkey, which a new password does not stop. */}
        {(user.passkeys > 0 || removePasskeys.isSuccess) && (
          <section className="flex flex-col gap-3 border-t border-border-soft pt-5">
            <h3 className="font-medium">{m.user_passkeys_title()}</h3>
            {removePasskeys.isSuccess ? (
              <p role="status" className="text-muted-foreground">
                {m.user_passkeys_removed({ name: user.displayName })}
              </p>
            ) : (
              <div className="flex items-center gap-3">
                <span className="flex-1 text-muted-foreground">
                  {m.user_passkeys_explain({ name: user.displayName, count: user.passkeys })}
                </span>
                <Button
                  variant="outline"
                  disabled={removePasskeys.isPending}
                  onClick={() =>
                    confirmingRemove
                      ? removePasskeys.mutate({ params: { path: { id: user.id } } })
                      : setConfirmingRemove(true)
                  }
                  onBlur={() => setConfirmingRemove(undefined)}
                >
                  {confirmingRemove ? m.common_confirm_remove() : m.user_passkeys_remove()}
                </Button>
              </div>
            )}
            {removePasskeys.isError && (
              <p role="alert" className="text-destructive">
                {errorMessage(removePasskeys.error)}
              </p>
            )}
          </section>
        )}
      </DialogContent>
    </Dialog>
  );
}
