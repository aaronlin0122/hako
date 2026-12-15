import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useRef } from 'react';
import { InfoTip } from '@/components/ui/info-tip';
import { Link } from '@tanstack/react-router';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Pills } from '@/components/ui/pills';
import { formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { lifetimesQuery, locksQuery } from './settingsQueries';
import { sectionTitle } from '@/components/ui/headings';

const friendDays = [
  { value: 7, label: m.common_days({ count: 7 }) },
  { value: 30, label: m.common_days({ count: 30 }) },
  { value: 90, label: m.common_days({ count: 90 }) },
  { value: 365, label: m.common_one_year() },
] as const;
const adminDays = [
  { value: 1, label: m.common_days({ count: 1 }) },
  { value: 7, label: m.common_days({ count: 7 }) },
  { value: 30, label: m.common_days({ count: 30 }) },
] as const;

/** Password, login lifetimes, login locks and the access log. */
export function SecuritySection() {
  const { data: locks } = useSuspenseQuery(locksQuery);
  const queryClient = useQueryClient();
  const lift = $api.useMutation('post', '/admin/login-locks/lift', {
    onSettled: () => invalidatePaths(queryClient, '/admin/login-locks'),
  });

  return (
    <section className="flex flex-col gap-4">
      <h2 className={sectionTitle}>{m.security_title()}</h2>
      {/* On a phone each label sits above its setting, which needs the width. */}
      <dl className="grid grid-cols-1 gap-y-1 text-muted-foreground max-md:[&>dd]:mb-3 max-md:[&>dd]:last:mb-0 max-md:[&>dt]:font-medium max-md:[&>dt]:text-foreground md:grid-cols-[120px_1fr] md:gap-y-3">
        <dt>{m.security_password()}</dt>
        <dd>
          <Link to="/account/security" className="text-foreground underline underline-offset-4">
            {m.security_password_link()}
          </Link>
        </dd>
        <dt>{m.security_lifetime()}</dt>
        <dd>
          <Lifetimes />
        </dd>
        <dt>{m.security_activity()}</dt>
        <dd>
          <Link to="/admin/activity" className="text-foreground underline underline-offset-4">
            {m.security_activity_link()}
          </Link>
        </dd>
        <dt>{m.security_locks()}</dt>
        <dd className="flex flex-col gap-3">
          <span>
            {m.security_locks_rule()}
            <InfoTip>{m.security_locks_more()}</InfoTip>
          </span>
          {locks.length === 0 ? (
            <span className="text-subtle-foreground">{m.security_no_locks()}</span>
          ) : (
            <ul className="flex flex-col">
              {locks.map((l) => (
                <li
                  key={`${l.kind}:${l.value}`}
                  className="flex items-center gap-3 border-b border-border-soft py-2 last:border-b-0"
                >
                  <span className="flex-1 text-foreground">
                    {l.kind === 'ip' ? m.security_lock_ip() : m.security_lock_account()}{' '}
                    <span className="font-mono text-[13px] break-all">{l.value}</span>
                    <span className="text-subtle-foreground">
                      {m.security_lock_until({ when: formatWhen(l.until) })}
                    </span>
                  </span>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={lift.isPending}
                    onClick={() => lift.mutate({ body: { kind: l.kind, value: l.value } })}
                  >
                    {m.security_unlock()}
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {lift.isError && (
            <span role="alert" className="text-destructive">
              {errorMessage(lift.error)}
            </span>
          )}
        </dd>
      </dl>
    </section>
  );
}

/** How long a login lasts without use; saved as soon as one is picked. */
function Lifetimes() {
  const { data } = useSuspenseQuery(lifetimesQuery);
  const queryClient = useQueryClient();
  // Saves go one at a time, so the server keeps the last pick; the answer to
  // an earlier one is not shown over a pick made since.
  const latest = useRef<typeof data>(undefined);
  const save = $api.useMutation('put', '/admin/session-lifetimes', {
    scope: { id: 'session-lifetimes' },
    onSuccess: (next, { body }) => {
      if (body === latest.current) queryClient.setQueryData(lifetimesQuery.queryKey, next);
    },
    onError: () => queryClient.invalidateQueries({ queryKey: lifetimesQuery.queryKey }),
  });
  // Shown at once, so a second pick before the first is saved builds on it
  // instead of sending the first one's old value back.
  const pick = (patch: Partial<typeof data>) => {
    const body = { ...data, ...patch };
    latest.current = body;
    queryClient.setQueryData(lifetimesQuery.queryKey, body);
    save.mutate({ body });
  };

  return (
    <div className="flex flex-col gap-3">
      <span>
        {m.security_lifetime_intro()}
        <InfoTip>{m.security_lifetime_more()}</InfoTip>
      </span>
      <div className="flex flex-col gap-1.5">
        <span className="text-[13px] text-subtle-foreground">{m.security_friend()}</span>
        <Pills
          label={m.security_friend_lifetime()}
          options={friendDays}
          value={data.friendDays}
          onChange={(v) => pick({ friendDays: v })}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <span className="text-[13px] text-subtle-foreground">{m.security_admin()}</span>
        <Pills
          label={m.security_admin_lifetime()}
          options={adminDays}
          value={data.adminDays}
          onChange={(v) => pick({ adminDays: v })}
        />
      </div>
      {save.isError && (
        <span role="alert" className="text-destructive">
          {errorMessage(save.error)}
        </span>
      )}
    </div>
  );
}
