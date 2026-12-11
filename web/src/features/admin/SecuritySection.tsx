import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Pills } from '@/components/ui/pills';
import { formatWhen } from '@/lib/format';

export const locksQuery = $api.queryOptions('get', '/admin/login-locks');
export const lifetimesQuery = $api.queryOptions('get', '/admin/session-lifetimes');

const friendDays = [
  { value: 7, label: '7 天' },
  { value: 30, label: '30 天' },
  { value: 90, label: '90 天' },
  { value: 365, label: '1 年' },
] as const;
const adminDays = [
  { value: 1, label: '1 天' },
  { value: 7, label: '7 天' },
  { value: 30, label: '30 天' },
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
      <h2 className="text-xl font-semibold">帳號安全</h2>
      <dl className="grid grid-cols-[120px_1fr] gap-y-3 text-fg-muted">
        <dt>密碼與裝置</dt>
        <dd>
          <Link to="/account" className="text-fg underline underline-offset-4">
            改密碼、看登入中的裝置、兩步驟驗證
          </Link>
        </dd>
        <dt>登入有效期</dt>
        <dd>
          <Lifetimes />
        </dd>
        <dt>存取紀錄</dt>
        <dd>
          <Link to="/admin/activity" className="text-fg underline underline-offset-4">
            誰在什麼時候登入、看了或下載了什麼
          </Link>
        </dd>
        <dt>登入封鎖</dt>
        <dd className="flex flex-col gap-3">
          <span>
            從外網登入時，同一個位址或帳號連續錯 5 次會鎖 1 分鐘，之後每錯一次時間加倍（位址最多 1 小時，帳號最多 15
            分鐘）。這台電腦、家中網路和 Tailscale 不會被鎖。
          </span>
          {locks.length === 0 ? (
            <span className="text-fg-subtle">目前沒有被鎖住的位址或帳號。</span>
          ) : (
            <ul className="flex flex-col">
              {locks.map((l) => (
                <li
                  key={`${l.kind}:${l.value}`}
                  className="flex items-center gap-3 border-b border-line-soft py-2 last:border-b-0"
                >
                  <span className="flex-1 text-fg">
                    {l.kind === 'ip' ? '位址 ' : '帳號 '}
                    <span className="font-mono text-[13px]">{l.value}</span>
                    <span className="text-fg-subtle"> · 到 {formatWhen(l.until)}</span>
                  </span>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={lift.isPending}
                    onClick={() => lift.mutate({ body: { kind: l.kind, value: l.value } })}
                  >
                    解除
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {lift.isError && (
            <span role="alert" className="text-accent">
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
  const save = $api.useMutation('put', '/admin/session-lifetimes', {
    onSuccess: (next) => queryClient.setQueryData(lifetimesQuery.queryKey, next),
  });
  const pick = (patch: Partial<typeof data>) => save.mutate({ body: { ...data, ...patch } });

  return (
    <div className="flex flex-col gap-3">
      <span>多久沒來就要重新登入。每天有用到就重新計算；改短會立刻套用到已登入的裝置。</span>
      <div className="flex flex-col gap-1.5">
        <span className="text-[13px] text-fg-subtle">朋友</span>
        <Pills
          label="朋友的登入有效期"
          options={friendDays}
          value={data.friendDays}
          onChange={(v) => pick({ friendDays: v })}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <span className="text-[13px] text-fg-subtle">管理者</span>
        <Pills
          label="管理者的登入有效期"
          options={adminDays}
          value={data.adminDays}
          onChange={(v) => pick({ adminDays: v })}
        />
      </div>
      {save.isError && (
        <span role="alert" className="text-accent">
          {errorMessage(save.error)}
        </span>
      )}
    </div>
  );
}
