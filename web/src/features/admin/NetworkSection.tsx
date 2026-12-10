import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import type { components } from '@/api/schema.gen';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { cn } from '@/lib/cn';
import { daysUntil, formatDate, formatWhen } from '@/lib/format';

// While a certificate is being requested, look again every few seconds.
export const networkQuery = $api.queryOptions('get', '/admin/network', undefined, {
  refetchInterval: (q) => {
    const n = q.state.data;
    return n?.host && !n.certExpires && !n.lastError && !n.listenError ? 3000 : false;
  },
});

/** The public address friends use, its certificate and a connection test. */
export function NetworkSection() {
  const { data: network } = useSuspenseQuery(networkQuery);
  const [host, setHost] = useState(network.host);
  const queryClient = useQueryClient();
  const save = $api.useMutation('put', '/admin/network', {
    onSuccess: (data) => {
      queryClient.setQueryData(networkQuery.queryKey, data);
      setHost(data.host);
      test.reset();
      void invalidatePaths(queryClient, '/system/status');
    },
  });
  const test = $api.useMutation('post', '/admin/network/test');
  const changed = host.trim().toLowerCase() !== network.host;

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">網路與分享</h2>
        <p className="text-fg-subtle">
          朋友從外面用這個網址連進來。路由器要把 TCP 443 轉到這台電腦，不用開 80；憑證由 hako 自動向 Let’s Encrypt
          申請和續期。
        </p>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ body: { host: host.trim() } });
        }}
      >
        <Field
          label="對外網址"
          mono
          placeholder="例如 hako.asuscomm.com"
          value={host}
          onValueChange={setHost}
          error={save.isError ? errorMessage(save.error) : undefined}
          hint="填路由器的 DDNS 主機名稱，不用加 https://。邀請、重設密碼和分享連結都會用這個網址。"
        />
        {changed && (
          <div className="flex gap-2">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? '儲存中…' : network.host && !host.trim() ? '關閉對外網址' : '儲存'}
            </Button>
            <Button variant="outline" onClick={() => setHost(network.host)}>
              還原
            </Button>
          </div>
        )}
      </form>

      <dl className="grid grid-cols-[120px_1fr] gap-y-2 text-fg-muted">
        <dt>HTTPS 連接埠</dt>
        <dd className={cn(network.listenError ? 'text-accent' : 'text-fg')}>{network.listenError || '已開啟'}</dd>
        <dt>憑證</dt>
        <dd className="text-fg">
          <CertStatus network={network} />
        </dd>
        <dt>後台</dt>
        <dd className="text-fg">只能從這台電腦、家中網路或 Tailscale 開啟（固定，不能改）</dd>
      </dl>

      {network.host && (
        <div className="flex flex-col gap-3">
          <Button variant="outline" className="self-start" disabled={test.isPending} onClick={() => test.mutate({})}>
            {test.isPending ? '測試中…' : '測試連線'}
          </Button>
          {test.isError && (
            <p role="alert" className="text-accent">
              {errorMessage(test.error)}
            </p>
          )}
          {test.data && (
            <ul className="flex flex-col gap-1.5 rounded-lg bg-surface px-4 py-3 text-fg-muted">
              <li>
                {test.data.resolveError
                  ? `找不到 ${network.host}：${test.data.resolveError}`
                  : `${network.host} 指向 ${test.data.addresses.join('、')}`}
              </li>
              {!test.data.resolveError && (
                <li className={test.data.reached ? 'text-ok' : 'text-accent'}>
                  {test.data.reached ? '從這台電腦用 HTTPS 連得上，憑證有效。' : `連不上：${test.data.connectError}`}
                </li>
              )}
              {!test.data.reached && !test.data.resolveError && (
                <li className="text-[13px] text-fg-subtle">
                  有些路由器不支援從家裡連自己的外部網址，所以這裡失敗不一定代表朋友連不到；可以用手機關掉 Wi-Fi
                  再開一次網址確認。
                </li>
              )}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}

type Network = components['schemas']['Network'];

function CertStatus({ network }: { network: Network }) {
  if (!network.host) return <span className="text-fg-muted">還沒設定對外網址</span>;
  if (network.certExpires) {
    return (
      <span>
        有效到 {formatDate(network.certExpires)}（還有 {daysUntil(network.certExpires)} 天，會自動續期）
        {network.certIssuer && <span className="text-fg-subtle"> · {network.certIssuer}</span>}
      </span>
    );
  }
  if (network.lastError) {
    return (
      <span className="text-accent">
        申請失敗（{network.lastErrorAt ? formatWhen(network.lastErrorAt) : ''}）：{network.lastError}
      </span>
    );
  }
  if (network.listenError) return <span className="text-fg-muted">HTTPS 連接埠沒開，無法申請</span>;
  return <span className="text-fg-muted">申請中…</span>;
}
