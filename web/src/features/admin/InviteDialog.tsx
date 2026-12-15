import { useQueryClient } from '@tanstack/react-query';
import { copyLabel, useCopy } from '@/lib/clipboard';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { RolePicker } from './RolePicker';
import { LinkBox, useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';

type InviteDialogProps = { open: boolean; onClose: () => void };

/** Choose roles, then show the one-time invite link. */
export function InviteDialog({ open, onClose }: InviteDialogProps) {
  const [note, setNote] = useState('');
  const [roles, setRoles] = useState<number[]>([]);
  const copied = useCopy();
  const queryClient = useQueryClient();

  const create = $api.useMutation('post', '/admin/invites', {
    onSuccess: () => invalidatePaths(queryClient, '/admin/invites'),
  });

  const close = () => {
    onClose();
    create.reset();
    setNote('');
    setRoles([]);
    copied.reset();
  };

  const { base, reach } = useLinkBase();
  const link = create.data ? `${base}/invite/${create.data.token}` : '';

  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{create.data ? m.invite_link() : m.users_invite()}</DialogTitle>
        </DialogHeader>
        {create.data ? (
          <>
            <p className="text-muted-foreground">{m.invite_link_intro()}</p>
            <LinkBox link={link} label={m.invite_link()} reach={reach} />
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={close}>
                {m.common_done()}
              </Button>
              <Button onClick={() => copied.copy(link)}>{copyLabel(copied.state, m.common_copy_link())}</Button>
            </div>
          </>
        ) : (
          <form
            className="flex flex-col gap-5"
            onSubmit={(e) => {
              e.preventDefault();
              create.mutate({
                body: { note: note.trim(), roles },
              });
            }}
          >
            <TextField
              label={m.invite_note()}
              hint={m.invite_note_hint()}
              maxLength={40}
              value={note}
              onValueChange={setNote}
            />
            <RolePicker value={roles} onChange={setRoles} />
            {create.isError && (
              <p role="alert" className="text-destructive">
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
      </DialogContent>
    </Dialog>
  );
}
