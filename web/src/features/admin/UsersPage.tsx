import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type AdminUser, type Invite } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { daysUntil, formatBytes, formatWhen } from '@/lib/format';
import { initial } from '@/lib/text';
import { InviteDialog } from './InviteDialog';
import { UserDialog } from './UserDialog';

export function UsersPage() {
  const [inviting, setInviting] = useState(false);
  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex items-end gap-4">
          <div className="flex flex-1 flex-col gap-1">
            <h1 className="text-xl font-semibold">使用者</h1>
            <p className="text-fg-subtle">朋友要有邀請連結才能建立帳號。</p>
          </div>
          <Button onClick={() => setInviting(true)}>邀請朋友</Button>
        </div>
        <UserTable />
      </section>
      <PendingInvites />
      <InviteDialog open={inviting} onClose={() => setInviting(false)} />
    </div>
  );
}

function permissionSummary(u: AdminUser): string {
  if (u.role === 'admin') return '全部';
  const parts = [u.canWatchAnime ? '看動漫' : null, '下載', u.canUpload ? '上傳' : null].filter(Boolean);
  let text = parts.join('、');
  if (u.canUpload && u.uploadQuotaBytes > 0) text += `（${formatBytes(u.uploadQuotaBytes)}）`;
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
    <div className="overflow-x-auto">
      <table className="w-full min-w-[640px] border-collapse text-left">
        <thead>
          <tr className="border-b border-line text-[13px] text-fg-subtle">
            <th className="py-2.5 font-medium">名字</th>
            <th className="py-2.5 font-medium">權限</th>
            <th className="py-2.5 font-medium">最後登入</th>
            <th className="py-2.5 font-medium">登入中的裝置</th>
            <th className="py-2.5" />
          </tr>
        </thead>
        <tbody>
          {users.map((u) => (
            <tr key={u.id} className="border-b border-line-soft">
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
              <td className="py-3.5 text-fg-muted">{u.disabled ? '已停用' : permissionSummary(u)}</td>
              <td className="py-3.5 text-fg-muted">{u.lastLoginAt ? formatWhen(u.lastLoginAt) : '還沒登入過'}</td>
              <td className="py-3.5 text-fg-muted">{u.activeSessions}</td>
              <td className="py-3.5 text-right">
                {u.role === 'friend' && (
                  <Button size="sm" variant="ghost" onClick={() => setEditing(u)}>
                    編輯
                  </Button>
                )}
                {u.role === 'friend' && (
                  <Button
                    size="sm"
                    variant={u.disabled ? 'outline' : 'danger'}
                    disabled={busy?.params.path.id === u.id}
                    onClick={() => (u.disabled ? enable : disable).mutate({ params: { path: { id: u.id } } })}
                  >
                    {u.disabled ? '重新啟用' : '停用'}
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
      <h2 className="font-semibold">還沒用掉的邀請</h2>
      <ul className="flex flex-col">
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
    <li className="flex items-center gap-4 border-b border-line-soft py-3">
      <span className="flex-1">{invite.note || '沒有備註'}</span>
      <span className="text-fg-subtle">{daysUntil(invite.expiresAt)} 天後失效</span>
      <Button
        size="sm"
        variant="danger"
        disabled={revoke.isPending}
        onClick={() => revoke.mutate({ params: { path: { id: invite.id } } })}
      >
        作廢
      </Button>
    </li>
  );
}
