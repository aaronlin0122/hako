import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths, statusQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatWhen } from '@/lib/format';
import { createPasskey, passkeyError, passkeysSupported } from '@/lib/passkey';
import { deviceName } from './device';

export const passkeysQuery = $api.queryOptions('get', '/auth/passkeys');

/** Passkeys: log in with the phone's or computer's lock instead of a password. */
export function PasskeySection() {
  const { data } = useSuspenseQuery(passkeysQuery);
  const queryClient = useQueryClient();
  const remove = $api.useMutation('delete', '/auth/passkeys/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/auth/passkeys'),
  });

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">通行金鑰</h2>
        <p className="text-fg-subtle">
          用手機或電腦的指紋、臉部辨識或螢幕鎖登入，不用打密碼，也不用兩步驟驗證碼。每把金鑰只能在加入它的網址上使用。
        </p>
      </div>
      {data.passkeys.length > 0 && (
        <ul className="flex flex-col">
          {data.passkeys.map((p) => (
            <li key={p.id} className="flex items-center gap-4 border-b border-line-soft py-3 last:border-b-0">
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="font-medium">{p.name}</span>
                <span className="text-[13px] text-fg-subtle">
                  {p.site} · {formatWhen(p.createdAt)}加入 ·{' '}
                  {p.lastUsedAt ? `最後使用 ${formatWhen(p.lastUsedAt)}` : '還沒用過'}
                </span>
              </div>
              <Button
                size="sm"
                variant="outline"
                disabled={remove.isPending && remove.variables.params.path.id === p.id}
                onClick={() => remove.mutate({ params: { path: { id: p.id } } })}
              >
                移除
              </Button>
            </li>
          ))}
        </ul>
      )}
      {remove.isError && (
        <p role="alert" className="text-accent">
          {errorMessage(remove.error)}
        </p>
      )}
      {data.here && passkeysSupported() ? <AddPasskey site={data.here} /> : <NotHere />}
    </section>
  );
}

function AddPasskey({ site }: { site: string }) {
  const [name, setName] = useState(() => deviceName(navigator.userAgent));
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const queryClient = useQueryClient();
  const begin = $api.useMutation('post', '/auth/passkeys/begin');
  const finish = $api.useMutation('post', '/auth/passkeys/finish');

  const add = async () => {
    setError(undefined);
    setBusy(true);
    try {
      const { options, ceremony } = await begin.mutateAsync({});
      const credential = await createPasskey(options);
      await finish.mutateAsync({ body: { ceremony, name: name.trim(), credential } });
      await invalidatePaths(queryClient, '/auth/passkeys');
    } catch (err) {
      setError(passkeyError(err) ?? errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        void add();
      }}
    >
      <div className="flex items-end gap-2">
        <Field label="這把金鑰的名稱" className="flex-1" maxLength={40} value={name} onValueChange={setName} />
        <Button type="submit" className="h-11" disabled={busy || !name.trim()}>
          {busy ? '等待裝置…' : '新增通行金鑰'}
        </Button>
      </div>
      {error ? (
        <span role="alert" className="text-[12.5px] text-accent">
          {error}
        </span>
      ) : (
        <span className="text-[12.5px] text-fg-subtle">會加在 {site} 上。</span>
      )}
    </form>
  );
}

/** Where browsers refuse passkeys: say where they work instead. */
function NotHere() {
  const { data: status } = useQuery(statusQuery);
  const publicUrl = status?.publicUrl ?? '';
  const local =
    status?.origin === 'loopback' ? `http://localhost${window.location.port ? `:${window.location.port}` : ''}` : '';
  return (
    <p className="text-fg-muted">
      這個網址不能使用通行金鑰（瀏覽器只允許 https 網址和 localhost）。
      {local && (
        <>
          在這台電腦可以改用{' '}
          <a href={`${local}/account`} className="text-fg underline underline-offset-4">
            {local}
          </a>{' '}
          開啟。
        </>
      )}
      {publicUrl ? (
        <>
          請從{' '}
          <a href={`${publicUrl}/account`} className="text-fg underline underline-offset-4">
            {publicUrl}
          </a>{' '}
          開啟 hako 再加入。
        </>
      ) : (
        '設定對外網址後，從對外網址開啟 hako 就能加入。'
      )}
    </p>
  );
}
