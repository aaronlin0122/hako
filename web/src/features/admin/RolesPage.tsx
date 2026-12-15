import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type Role } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { pageTitle } from '@/components/ui/headings';
import { useArmed } from '@/lib/use-armed';
import { RoleDialog } from './RoleDialog';
import { grantSummary } from './grants';
import { m } from '@/paraglide/messages';

/** 身分組: what each role grants and how many friends have it. */
export function RolesPage() {
  const { data: roles } = useSuspenseQuery($api.queryOptions('get', '/admin/roles'));
  const [editing, setEditing] = useState<Role | 'new'>();
  return (
    <section className="flex flex-col gap-4">
      <div className="flex items-end gap-4">
        <div className="flex flex-1 flex-col gap-1">
          <h1 className={pageTitle}>{m.admin_tab_roles()}</h1>
          <p className="text-subtle-foreground">{m.roles_intro()}</p>
        </div>
        <Button onClick={() => setEditing('new')}>{m.roles_new()}</Button>
      </div>
      <Card render={<ul />} variant="list">
        {roles.map((r) => (
          <RoleRow key={r.id} role={r} onEdit={() => setEditing(r)} />
        ))}
      </Card>
      {editing && <RoleDialog role={editing === 'new' ? undefined : editing} onClose={() => setEditing(undefined)} />}
    </section>
  );
}

function RoleRow({ role, onEdit }: { role: Role; onEdit: () => void }) {
  const [confirming, setConfirming] = useArmed<true>();
  const queryClient = useQueryClient();
  const remove = $api.useMutation('delete', '/admin/roles/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/admin/roles', '/admin/users', '/admin/invites'),
  });
  const name = role.base ? m.roles_base() : role.name;
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-medium wrap-break-word">{name}</span>
        <span className="text-[13px] text-muted-foreground">{grantSummary(role.permissions)}</span>
      </div>
      <span className="text-subtle-foreground">
        {role.base ? m.roles_everyone() : m.roles_members({ count: role.members })}
      </span>
      <div className="flex gap-1">
        <Button
          size="sm"
          variant="ghost"
          aria-label={m.common_action_for({ action: m.common_edit(), name })}
          onClick={onEdit}
        >
          {m.common_edit()}
        </Button>
        {!role.base && (
          <Button
            size="sm"
            variant="destructive"
            disabled={remove.isPending}
            aria-label={m.common_action_for({ action: m.common_delete(), name })}
            onClick={() => (confirming ? remove.mutate({ params: { path: { id: role.id } } }) : setConfirming(true))}
            onBlur={() => setConfirming(undefined)}
          >
            {confirming ? m.common_confirm_delete() : m.common_delete()}
          </Button>
        )}
      </div>
      {remove.isError && (
        <p role="alert" className="w-full text-[13px] text-destructive">
          {errorMessage(remove.error)}
        </p>
      )}
    </li>
  );
}
