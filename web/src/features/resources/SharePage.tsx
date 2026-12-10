import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState, type ReactNode } from 'react';
import { api, errorMessage, unwrap } from '@/api/client';
import { shareQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatBytes, formatDate, formatWhen } from '@/lib/format';
import { Cover } from './Cover';
import { Description, Facts, FileList, ZipLink } from './ResourceInfo';

/** What someone without an account sees through a share link. */
export function SharePage({ token }: { token: string }) {
  const share = useQuery(shareQuery(token));
  const base = `/api/s/${encodeURIComponent(token)}`;

  if (share.isPending) return <Shell>{null}</Shell>;
  if (share.isError) {
    return (
      <Shell>
        <h1 className="text-[28px] font-bold">這個連結不能用了</h1>
        <p className="text-fg-muted">連結可能已經過期或被停用。請跟分享給你的人要一個新的。</p>
      </Shell>
    );
  }
  const r = share.data.resource;
  if (share.data.locked || !r) {
    return (
      <Shell>
        <Unlock token={token} />
      </Shell>
    );
  }
  return (
    <Shell>
      <div className="grid gap-8 md:grid-cols-[minmax(0,440px)_1fr]">
        <Cover src={r.hasCover ? `${base}/cover` : undefined} category={r.category} />
        <div className="flex flex-col gap-6">
          <h1 className="text-[28px] leading-tight font-bold break-words">{r.title}</h1>
          <Facts
            rows={[
              ['大小', formatBytes(r.sizeBytes)],
              ['檔案', `${r.files.length} 個`],
              ['分享者', r.creatorName],
              ...(r.publishedAt ? [['新增', formatWhen(r.publishedAt)] as [string, string]] : []),
            ]}
          />
          <div>
            <ZipLink href={`${base}/zip`} disabled={r.files.length === 0} />
          </div>
          {share.data.expiresAt && (
            <p className="text-[13px] text-fg-subtle">這個連結{formatDate(share.data.expiresAt)}到期。</p>
          )}
        </div>
      </div>
      <FileList files={r.files} href={(f) => `${base}/files/${f.id}`} />
      <Description text={r.description} />
    </Shell>
  );
}

function Shell({ children }: { children: ReactNode }) {
  return (
    <main className="mx-auto flex max-w-[1100px] flex-col gap-8 px-6 pt-8 pb-24 md:px-12">
      <span className="text-xl font-bold tracking-tight">hako</span>
      {children}
    </main>
  );
}

function Unlock({ token }: { token: string }) {
  const [password, setPassword] = useState('');
  const queryClient = useQueryClient();
  const unlock = useMutation({
    mutationFn: () => unwrap(api.POST('/s/{token}/unlock', { params: { path: { token } }, body: { password } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: shareQuery(token).queryKey }),
  });
  return (
    <form
      className="flex w-[380px] max-w-full flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        unlock.mutate();
      }}
    >
      <div className="flex flex-col gap-2">
        <h1 className="text-[28px] font-bold">需要密碼</h1>
        <p className="text-fg-muted">分享給你的人設了密碼，輸入後就能下載。</p>
      </div>
      <Field
        label="密碼"
        type="password"
        autoFocus
        maxLength={64}
        value={password}
        onValueChange={setPassword}
        error={unlock.isError ? errorMessage(unlock.error) : undefined}
      />
      <Button type="submit" className="h-11" disabled={unlock.isPending || !password}>
        {unlock.isPending ? '確認中…' : '打開'}
      </Button>
    </form>
  );
}
