import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { cardList } from '@/components/ui/card';
import { useState } from 'react';
import { $api, errorMessage, type AdminUser, type Invite } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { daysUntil, formatBytes, formatWhen } from '@/lib/format';
import { initial } from '@/lib/text';
import { InviteDialog } from './InviteDialog';
import { UserDialog } from './UserDialog';
import { m } from '@/paraglide/messages';

export function UsersPage() {
  const [inviting, setInviting] = useState(false);
  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex items-end gap-4">
          <div className="flex flex-1 flex-col gap-1">
            <h1 className="text-xl font-semibold">{m.admin_tab_users()}</h1>
            <p className="text-fg-subtle">{m.users_intro()}</p>
          </div>
          <Button onClick={() => setInviting(true)}>{m.users_invite()}</Button>
        </div>
        <UserTable />
      </section>
      <PendingInvites />
      <InviteDialog open={inviting} onClose={() => setInviting(false)} />
    </div>
  );
}

function permissionSummary(u: AdminUser): string {
  if (u.role === 'admin') return m.resources_all();
  const parts = [
    u.canWatchAnime ? m.perm_watch() : null,
    m.resource_download(),
    u.canUpload ? m.new_resource_friend() : null,
  ].filter(Boolean);
  let text: string = parts.join(m.list_separator());
  if (u.canUpload && u.uploadQuotaBytes > 0) text += m.users_quota({ size: formatBytes(u.uploadQuotaBytes) });
  return text;
}

function UserTable() {
  const { data: users } = useSuspenseQuery($api.queryOptions('get', '/admin/users'));
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<AdminUser>();
  const onSettled = () => invalidatePaths(queryClient, '/admin/users');
  const disable = $api.useMutation('post', '/admin/users/{id}/disable', { onSettled });
  const enable = $api.useMutation('post', '/admin/users/{id}/enable', { onSettled });
  const busy = disable.isPending ? disable.variables : enable.isPending ? enable.variables : undefined;
  const toggleError = disable.error ?? enable.error;

  return (
    <div className="overflow-x-auto rounded-2xl border border-line bg-raised">
      <table className="w-full min-w-[640px] border-collapse text-left [&_td]:px-4 [&_th]:px-4">
        <thead>
          <tr className="border-b border-line text-[13px] text-fg-subtle">
            <th className="py-2.5 font-medium">{m.users_col_name()}</th>
            <th className="py-2.5 font-medium">{m.users_col_permissions()}</th>
            <th className="py-2.5 font-medium">{m.users_col_last_login()}</th>
            <th className="py-2.5 font-medium">{m.users_col_devices()}</th>
            <th className="py-2.5" />
          </tr>
        </thead>
        <tbody>
          {users.map((u) => (
            <tr key={u.id} className="border-b border-line-soft last:border-b-0">
              <td className="py-3.5">
                <div className="flex items-center gap-3">
                  <span className="grid size-8 shrink-0 place-items-center rounded-full bg-avatar font-semibold text-on-avatar">
                    {initial(u.displayName)}
                  </span>
                  <div className="flex flex-col">
                    <span className={u.disabled ? 'text-fg-subtle line-through' : 'font-medium'}>{u.displayName}</span>
                    <span className="font-mono text-[12.5px] text-fg-subtle">{u.username}</span>
                  </div>
                </div>
              </td>
              <td className="py-3.5 text-fg-muted">{u.disabled ? m.users_disabled() : permissionSummary(u)}</td>
              <td className="py-3.5 text-fg-muted">
                {u.lastLoginAt ? formatWhen(u.lastLoginAt) : m.users_never_logged_in()}
              </td>
              <td className="py-3.5 text-fg-muted">{u.activeSessions}</td>
              <td className="py-3.5 text-right">
                {u.role === 'friend' && (
                  <Button size="sm" variant="ghost" onClick={() => setEditing(u)}>
                    {m.common_edit()}
                  </Button>
                )}
                {u.role === 'friend' && (
                  <Button
                    size="sm"
                    variant={u.disabled ? 'outline' : 'danger'}
                    disabled={busy?.params.path.id === u.id}
                    onClick={() => (u.disabled ? enable : disable).mutate({ params: { path: { id: u.id } } })}
                  >
                    {u.disabled ? m.users_enable() : m.common_disable()}
                  </Button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {editing && <UserDialog user={editing} onClose={() => setEditing(undefined)} />}
      {toggleError && (
        <p role="alert" className="pt-3 text-accent">
          {errorMessage(toggleError)}
        </p>
      )}
    </div>
  );
}

function PendingInvites() {
  const { data: invites } = useSuspenseQuery($api.queryOptions('get', '/admin/invites'));
  if (invites.length === 0) return null;
  return (
    <section className="flex flex-col gap-3">
      <h2 className="font-semibold">{m.users_pending_invites()}</h2>
      <ul className={cardList}>
        {invites.map((inv) => (
          <PendingInvite key={inv.id} invite={inv} />
        ))}
      </ul>
    </section>
  );
}

function PendingInvite({ invite }: { invite: Invite }) {
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/admin/invites/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/admin/invites'),
  });
  return (
    <li className="flex items-center gap-4 px-4 py-3">
      <span className="flex-1">{invite.note || m.users_no_note()}</span>
      <span className="text-fg-subtle">{m.users_invite_expires({ days: daysUntil(invite.expiresAt) })}</span>
      <Button
        size="sm"
        variant="danger"
        disabled={revoke.isPending}
        onClick={() => revoke.mutate({ params: { path: { id: invite.id } } })}
      >
        {m.users_revoke()}
      </Button>
    </li>
  );
}
