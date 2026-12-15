import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { cn } from 'cn';
import { Card } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useState } from 'react';
import { useArmed } from '@/lib/use-armed';
import { $api, errorMessage, type AdminUser, type Invite } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { formatBytes, formatWhen } from '@/lib/format';
import { initial } from '@/lib/text';
import { grantSummary } from './grants';
import { InviteDialog } from './InviteDialog';
import { UserDialog } from './UserDialog';
import { m } from '@/paraglide/messages';
import { pageTitle, sectionTitle } from '@/components/ui/headings';

export function UsersPage() {
  const [inviting, setInviting] = useState(false);
  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex items-end gap-4">
          <div className="flex flex-1 flex-col gap-1">
            <h1 className={pageTitle}>{m.admin_tab_users()}</h1>
            <p className="text-subtle-foreground">{m.users_intro()}</p>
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
  if (u.role === 'admin') return m.common_all();
  const p = u.permissions;
  const quota = {
    used: formatBytes(u.uploadedBytes),
    size: p.uploadQuotaBytes > 0 ? formatBytes(p.uploadQuotaBytes) : m.quota_unlimited(),
  };
  const full = p.uploadQuotaBytes > 0 && u.uploadedBytes >= p.uploadQuotaBytes;
  return grantSummary(p, full ? m.users_upload_full(quota) : m.users_upload(quota));
}

function UserTable() {
  const { data: users } = useSuspenseQuery($api.queryOptions('get', '/admin/users'));
  const { data: roles } = useSuspenseQuery($api.queryOptions('get', '/admin/roles'));
  const roleName = new Map(roles.map((r) => [r.id, r.name]));
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<AdminUser>();
  // Disabling ends the friend's sessions: it takes a second tap.
  const [confirmDisable, setConfirmDisable] = useArmed<number>();
  const onSettled = () => invalidatePaths(queryClient, '/admin/users');
  const disable = $api.useMutation('post', '/admin/users/{id}/disable', { onSettled });
  const enable = $api.useMutation('post', '/admin/users/{id}/enable', { onSettled });
  const busy = disable.isPending ? disable.variables : enable.isPending ? enable.variables : undefined;
  const toggleError = disable.error ?? enable.error;

  return (
    <Card className="overflow-hidden">
      <Table className="max-md:block md:min-w-[640px] md:[&_td]:px-4 md:[&_th]:px-4">
        <TableHeader className="max-md:hidden">
          <TableRow>
            <TableHead className="py-2.5 font-medium">{m.users_col_name()}</TableHead>
            <TableHead className="py-2.5 font-medium">{m.users_col_permissions()}</TableHead>
            <TableHead className="py-2.5 font-medium">{m.users_col_last_login()}</TableHead>
            <TableHead className="py-2.5 font-medium">{m.users_col_devices()}</TableHead>
            <TableHead className="py-2.5">
              <span className="sr-only">{m.users_col_actions()}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        {/* On phones each person stacks: name beside the buttons, then what
            they may do, then when they last logged in and on how many devices. */}
        <TableBody className="max-md:block">
          {users.map((u) => (
            <TableRow
              key={u.id}
              className="max-md:grid max-md:grid-cols-[minmax(0,1fr)_auto] max-md:items-center max-md:gap-x-3 max-md:gap-y-1 max-md:px-4 max-md:py-3 max-md:[&>td]:p-0"
            >
              <TableCell className="py-3.5 max-md:col-start-1 max-md:row-start-1">
                <div className="flex min-w-0 items-center gap-3">
                  <span className="grid size-8 shrink-0 place-items-center rounded-full bg-avatar font-semibold text-on-avatar">
                    {initial(u.displayName)}
                  </span>
                  <div className="flex min-w-0 flex-col">
                    <Link
                      to="/admin/activity"
                      search={{ user: u.id }}
                      title={m.users_activity({ name: u.displayName })}
                      className={cn(
                        'w-fit max-w-full wrap-break-word hover:underline hover:underline-offset-4',
                        u.disabled ? 'text-subtle-foreground line-through' : 'font-medium',
                      )}
                    >
                      {u.displayName}
                    </Link>
                    <span className="font-mono text-[12.5px] text-subtle-foreground">{u.username}</span>
                  </div>
                </div>
              </TableCell>
              <TableCell className="py-3.5 text-muted-foreground max-md:col-span-2 max-md:pt-1.5">
                {u.disabled ? (
                  m.users_disabled()
                ) : (
                  <>
                    {u.roles.length > 0 && (
                      <span className="block text-foreground">
                        {u.roles.map((id) => roleName.get(id)).join(m.list_separator())}
                      </span>
                    )}
                    {permissionSummary(u)}
                  </>
                )}
              </TableCell>
              <TableCell className="py-3.5 text-muted-foreground max-md:text-[13px]">
                {u.lastLoginAt ? (
                  <>
                    <span className="md:hidden">{m.users_last_login_at({ when: formatWhen(u.lastLoginAt) })}</span>
                    <span className="max-md:hidden">{formatWhen(u.lastLoginAt)}</span>
                  </>
                ) : (
                  m.users_never_logged_in()
                )}
              </TableCell>
              <TableCell className="py-3.5 text-muted-foreground max-md:text-right max-md:text-[13px]">
                <span className="md:hidden">{m.users_devices_count({ count: u.activeSessions })}</span>
                <span className="max-md:hidden">{u.activeSessions}</span>
              </TableCell>
              <TableCell className="py-3.5 text-right max-md:col-start-2 max-md:row-start-1">
                {u.role === 'friend' && (
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={m.common_action_for({ action: m.common_edit(), name: u.displayName })}
                    onClick={() => setEditing(u)}
                  >
                    {m.common_edit()}
                  </Button>
                )}
                {u.role === 'friend' && (
                  <Button
                    size="sm"
                    variant={u.disabled ? 'outline' : 'destructive'}
                    disabled={busy?.params.path.id === u.id}
                    aria-label={m.common_action_for({
                      action: u.disabled ? m.users_enable() : m.common_disable(),
                      name: u.displayName,
                    })}
                    onClick={() => {
                      if (!u.disabled && confirmDisable !== u.id) return setConfirmDisable(u.id);
                      setConfirmDisable(undefined);
                      (u.disabled ? enable : disable).mutate({ params: { path: { id: u.id } } });
                    }}
                    onBlur={() => setConfirmDisable(undefined)}
                  >
                    {u.disabled
                      ? m.users_enable()
                      : confirmDisable === u.id
                        ? m.common_confirm_disable()
                        : m.common_disable()}
                  </Button>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {editing && <UserDialog user={editing} onClose={() => setEditing(undefined)} />}
      {toggleError && (
        <p role="alert" className="pt-3 text-destructive">
          {errorMessage(toggleError)}
        </p>
      )}
    </Card>
  );
}

function PendingInvites() {
  const { data: invites } = useSuspenseQuery($api.queryOptions('get', '/admin/invites'));
  if (invites.length === 0) return null;
  return (
    <section className="flex flex-col gap-3">
      <h2 className={sectionTitle}>{m.users_pending_invites()}</h2>
      <Card render={<ul />} variant="list">
        {invites.map((inv) => (
          <PendingInvite key={inv.id} invite={inv} />
        ))}
      </Card>
    </section>
  );
}

function PendingInvite({ invite }: { invite: Invite }) {
  const [confirming, setConfirming] = useArmed<true>();
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/admin/invites/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/admin/invites'),
  });
  return (
    <li className="flex items-center gap-4 px-4 py-3">
      <span className="flex-1">{invite.note || m.users_no_note()}</span>
      <span className="text-subtle-foreground">{m.users_invite_expires({ when: formatWhen(invite.expiresAt) })}</span>
      <Button
        size="sm"
        variant="destructive"
        disabled={revoke.isPending}
        aria-label={invite.note ? m.common_action_for({ action: m.users_revoke(), name: invite.note }) : undefined}
        onClick={() => (confirming ? revoke.mutate({ params: { path: { id: invite.id } } }) : setConfirming(true))}
        onBlur={() => setConfirming(undefined)}
      >
        {confirming ? m.users_confirm_revoke() : m.users_revoke()}
      </Button>
      {revoke.isError && (
        <span role="alert" className="text-[13px] text-destructive">
          {errorMessage(revoke.error)}
        </span>
      )}
    </li>
  );
}
