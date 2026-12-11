import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type User } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { PasswordStrength } from '@/features/auth/PasswordStrength';
import { firstError, passwordSchema } from '@/features/auth/schemas';
import { formatWhen } from '@/lib/format';
import { deviceName } from './device';
import { PasskeySection } from './PasskeySection';
import { TwoFactorSection } from './TwoFactorSection';

export const devicesQuery = $api.queryOptions('get', '/auth/sessions');

/** The viewer's own account: devices, password, passkeys and two-step verification. */
export function AccountPage({ user }: { user: User }) {
  return (
    <main className="mx-auto flex max-w-[720px] flex-col gap-12 px-6 pt-4 pb-24">
      <div className="flex flex-col gap-1">
        <h1 className="text-[28px] font-bold">帳號</h1>
        <p className="text-fg-muted">
          {user.displayName}（{user.username}）
        </p>
      </div>
      <Devices />
      <ChangePassword />
      <PasskeySection />
      <TwoFactorSection />
    </main>
  );
}

function Devices() {
  const { data: devices } = useSuspenseQuery(devicesQuery);
  const queryClient = useQueryClient();
  const end = $api.useMutation('delete', '/auth/sessions/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/auth/sessions'),
  });
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">登入中的裝置</h2>
        <p className="text-fg-subtle">手機掉了或在別人的電腦登入過，可以在這裡把它登出。</p>
      </div>
      <ul className="flex flex-col">
        {devices.map((d) => (
          <li key={d.id} className="flex items-center gap-4 border-b border-line-soft py-3 last:border-b-0">
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="font-medium">
                {deviceName(d.userAgent)}
                {d.current && (
                  <span className="ml-2 rounded-full bg-surface px-2 py-0.5 text-xs font-normal text-fg-muted">
                    這台裝置
                  </span>
                )}
              </span>
              <span className="text-[13px] text-fg-subtle">
                {d.ip} · 最後使用 {formatWhen(d.lastSeenAt)} · {formatWhen(d.createdAt)}登入
              </span>
            </div>
            {!d.current && (
              <Button
                size="sm"
                variant="outline"
                disabled={end.isPending && end.variables.params.path.id === d.id}
                onClick={() => end.mutate({ params: { path: { id: d.id } } })}
              >
                登出
              </Button>
            )}
          </li>
        ))}
      </ul>
      {end.isError && (
        <p role="alert" className="text-accent">
          {errorMessage(end.error)}
        </p>
      )}
    </section>
  );
}

function ChangePassword() {
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [invalid, setInvalid] = useState<string>();
  const queryClient = useQueryClient();
  const change = $api.useMutation('put', '/auth/password', {
    onSuccess: () => {
      setCurrent('');
      setNext('');
      void invalidatePaths(queryClient, '/auth/sessions');
    },
  });
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">改密碼</h2>
        <p className="text-fg-subtle">改好後，除了這台以外的裝置都會登出。</p>
      </div>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          const checked = passwordSchema.safeParse(next);
          if (!checked.success) {
            setInvalid(firstError(checked.error.issues));
            return;
          }
          setInvalid(undefined);
          change.mutate({ body: { current, next } });
        }}
      >
        <Field
          label="目前的密碼"
          type="password"
          autoComplete="current-password"
          value={current}
          onValueChange={(v) => {
            setCurrent(v);
            change.reset();
          }}
          error={change.isError ? errorMessage(change.error) : undefined}
        />
        <Field
          label="新密碼"
          type="password"
          autoComplete="new-password"
          value={next}
          onValueChange={(v) => {
            setNext(v);
            change.reset();
          }}
          error={invalid}
          hint={<PasswordStrength password={next} />}
        />
        <div className="flex items-center gap-4">
          <Button type="submit" disabled={change.isPending || !current || !next}>
            {change.isPending ? '更新中…' : '更新密碼'}
          </Button>
          {change.isSuccess && <span className="text-fg-muted">密碼已更新。</span>}
        </div>
      </form>
    </section>
  );
}
