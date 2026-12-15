import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type Permissions, type Role } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { PermissionFields } from './PermissionFields';
import { GB } from './quota';
import { m } from '@/paraglide/messages';

/** A new role grants nothing until the admin ticks something. */
const nothing: Permissions = {
  anime: 'none',
  manga: 'none',
  music: 'none',
  resources: 'none',
  r18: false,
  canUpload: false,
  uploadQuotaBytes: 20 * GB,
  canOrganize: false,
  canTrash: false,
  skipReview: false,
  canShare: false,
};

type RoleDialogProps = { role?: Role; onClose: () => void };

/** Create a role, or change one's name and what it grants. */
export function RoleDialog({ role, onClose }: RoleDialogProps) {
  const [name, setName] = useState(role?.name ?? '');
  const [permissions, setPermissions] = useState<Permissions>(() =>
    role
      ? {
          ...role.permissions,
          uploadQuotaBytes: role.permissions.canUpload ? role.permissions.uploadQuotaBytes : 20 * GB,
        }
      : nothing,
  );
  const queryClient = useQueryClient();
  const onSuccess = async () => {
    await invalidatePaths(queryClient, '/admin/roles', '/admin/users', '/admin/invites');
    onClose();
  };
  const create = $api.useMutation('post', '/admin/roles', { onSuccess });
  const update = $api.useMutation('put', '/admin/roles/{id}', { onSuccess });
  const saving = create.isPending || update.isPending;
  const error = create.error ?? update.error;

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{role ? (role.base ? m.roles_base() : role.name) : m.roles_new()}</DialogTitle>
        </DialogHeader>
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            const body = {
              name: name.trim(),
              permissions: {
                ...permissions,
                uploadQuotaBytes: permissions.canUpload ? permissions.uploadQuotaBytes : 0,
              },
            };
            if (role) update.mutate({ params: { path: { id: role.id } }, body });
            else create.mutate({ body });
          }}
        >
          {role?.base && <p className="text-muted-foreground">{m.roles_base_note()}</p>}
          {!role?.base && (
            <TextField label={m.roles_name()} required maxLength={30} value={name} onValueChange={setName} />
          )}
          <PermissionFields value={permissions} onChange={setPermissions} />
          {error && (
            <p role="alert" className="text-destructive">
              {errorMessage(error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={onClose}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? m.common_saving() : m.common_save()}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
