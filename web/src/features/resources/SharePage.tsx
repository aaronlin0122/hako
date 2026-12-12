import { Logo } from '@/components/ui/logo';
import { useTitle } from '@/components/ui/use-title';
import { useQueryClient } from '@tanstack/react-query';
import { useState, type ReactNode } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { formatBytes, formatDate, formatWhen } from '@/lib/format';
import { Cover } from './Cover';
import { Description, FactTable, FileList, ZipLink } from './ResourceInfo';
import { AuthLayout } from '@/features/auth/AuthLayout';
import { m } from '@/paraglide/messages';

/** What someone without an account sees through a share link. */
export function SharePage({ token }: { token: string }) {
  const share = $api.useQuery('get', '/s/{token}', { params: { path: { token } } });
  useTitle(share.data?.resource?.title);
  const base = `/api/s/${encodeURIComponent(token)}`;
  const [adult, setAdult] = useState(false);

  if (share.isPending) return <Shell>{null}</Shell>;
  if (share.isError) {
    return (
      <AuthLayout title={m.link_unusable()} intro={m.share_unusable_intro()}>
        {null}
      </AuthLayout>
    );
  }
  const r = share.data.resource;
  if (share.data.locked || !r) return <Unlock token={token} />;
  if (share.data.r18 && !adult) return <AgeCheck onConfirm={() => setAdult(true)} />;
  return (
    <Shell>
      <div className="grid grid-cols-1 gap-8 md:grid-cols-[minmax(0,440px)_minmax(0,1fr)]">
        <Cover
          src={r.hasCover ? `${base}/cover` : undefined}
          category={r.category}
          // Shown to one who said they are an adult.
          r18={false}
          className="rounded-2xl shadow-card"
        />
        <div className="flex flex-col gap-6">
          <h1 className="text-[28px] leading-tight font-bold tracking-tight break-words md:text-[34px]">{r.title}</h1>
          <FactTable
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
            <p className="text-[13px] text-subtle-foreground">
              {m.share_expires({ date: formatDate(share.data.expiresAt) })}
            </p>
          )}
          <Description text={r.description} />
        </div>
      </div>
      <FileList
        files={r.files}
        href={(f) => `${base}/files/${f.id}`}
        album={{ title: r.title, cover: r.hasCover ? `${base}/cover` : undefined }}
        isBook={r.category === 'book'}
        canDownload
      />
    </Shell>
  );
}

function Shell({ children }: { children: ReactNode }) {
  return (
    <main id="main" className="mx-auto flex max-w-[1100px] flex-col gap-8 px-5 pt-6 pb-24 md:px-10 md:pt-8">
      <Logo />
      {children}
    </main>
  );
}

/** Before what is marked R18, the visitor says they are an adult. */
function AgeCheck({ onConfirm }: { onConfirm: () => void }) {
  return (
    <AuthLayout title={m.share_r18_title()} intro={m.share_r18_intro()}>
      <Button className="h-11" onClick={onConfirm}>
        {m.share_r18_confirm()}
      </Button>
    </AuthLayout>
  );
}

function Unlock({ token }: { token: string }) {
  const [password, setPassword] = useState('');
  const queryClient = useQueryClient();
  const unlock = $api.useMutation('post', '/s/{token}/unlock', {
    onSuccess: () => invalidatePaths(queryClient, '/s/'),
  });
  return (
    <AuthLayout title={m.share_password_title()} intro={m.share_password_intro()}>
      <form
        className="flex flex-col gap-5"
        onSubmit={(e) => {
          e.preventDefault();
          unlock.mutate({ params: { path: { token } }, body: { password } });
        }}
      >
        <TextField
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
    </AuthLayout>
  );
}
