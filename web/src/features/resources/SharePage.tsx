import { useQueryClient } from '@tanstack/react-query';
import { useState, type ReactNode } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatBytes, formatDate, formatWhen } from '@/lib/format';
import { Cover } from './Cover';
import { Description, Facts, FileList, ZipLink } from './ResourceInfo';
import { m } from '@/paraglide/messages';

/** What someone without an account sees through a share link. */
export function SharePage({ token }: { token: string }) {
  const share = $api.useQuery('get', '/s/{token}', { params: { path: { token } } });
  const base = `/api/s/${encodeURIComponent(token)}`;

  if (share.isPending) return <Shell>{null}</Shell>;
  if (share.isError) {
    return (
      <Shell>
        <h1 className="text-[28px] font-bold">{m.link_unusable()}</h1>
        <p className="text-fg-muted">{m.share_unusable_intro()}</p>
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
              [m.fact_size(), formatBytes(r.sizeBytes)],
              [m.fact_files(), m.fact_files_count({ count: r.files.length })],
              [m.fact_creator(), r.creatorName],
              ...(r.publishedAt ? [[m.fact_added(), formatWhen(r.publishedAt)] as [string, string]] : []),
            ]}
          />
          <div>
            <ZipLink href={`${base}/zip`} disabled={r.files.length === 0} />
          </div>
          {share.data.expiresAt && (
            <p className="text-[13px] text-fg-subtle">{m.share_expires({ date: formatDate(share.data.expiresAt) })}</p>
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
  const unlock = $api.useMutation('post', '/s/{token}/unlock', {
    onSuccess: () => invalidatePaths(queryClient, '/s/'),
  });
  return (
    <form
      className="flex w-[380px] max-w-full flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        unlock.mutate({ params: { path: { token } }, body: { password } });
      }}
    >
      <div className="flex flex-col gap-2">
        <h1 className="text-[28px] font-bold">{m.share_password_title()}</h1>
        <p className="text-fg-muted">{m.share_password_intro()}</p>
      </div>
      <Field
        label={m.field_password()}
        type="password"
        autoFocus
        maxLength={64}
        value={password}
        onValueChange={setPassword}
        error={unlock.isError ? errorMessage(unlock.error) : undefined}
      />
      <Button type="submit" className="h-11" disabled={unlock.isPending || !password}>
        {unlock.isPending ? m.code_checking() : m.share_open()}
      </Button>
    </form>
  );
}
