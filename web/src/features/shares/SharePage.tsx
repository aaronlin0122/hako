import { Logo } from '@/components/ui/logo';
import { pageFrame } from '@/components/ui/page';
import { cn } from 'cn';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState, type ReactNode } from 'react';
import { $api, errorMessage, errorStatus } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { SharedResource } from '@/features/resources/SharedResource';
import { SharedSeries } from '@/features/manga/SharedSeries';
import { SharedWork } from '@/features/anime/SharedWork';
import { AuthLayout } from '@/features/auth/AuthLayout';
import { m } from '@/paraglide/messages';
import { useAdult } from './adult';

/**
 * The share a link opens. Only a link that is gone says so: any other
 * failure keeps what is on screen or, with nothing yet, shows the page that
 * tries again until hako answers. A phone back from sleep, or hako
 * restarting after an update, is no reason to call the link dead.
 */
export function useShare(token: string) {
  const share = $api.useQuery('get', '/s/{token}', { params: { path: { token } } });
  // Asked again as it runs out, so a page left open says so before a
  // download is tapped and answered with a bare error.
  const expiresAt = share.data?.expiresAt;
  const { refetch } = share;
  useEffect(() => {
    if (!expiresAt) return;
    const left = Date.parse(expiresAt) - Date.now();
    if (left > 2 ** 31 - 1) return; // further off than a timer reaches
    const timer = window.setTimeout(() => void refetch(), Math.max(0, left) + 1000);
    return () => window.clearTimeout(timer);
  }, [expiresAt, refetch]);
  // 422: a token no link could have, as from a mistyped or padded address.
  const gone = share.isError && [404, 422].includes(errorStatus(share.error) ?? 0);
  if (share.isError && !gone && share.data === undefined) throw share.error;
  return { data: gone ? undefined : share.data, gone };
}

/** What someone without an account sees through a share link. */
export function SharePage({ token }: { token: string }) {
  const share = useShare(token);
  const [adult, confirmAdult] = useAdult(token);

  if (share.gone) return <Unusable />;
  if (!share.data) return <Shell>{null}</Shell>;
  const { resource, manga, anime } = share.data;
  if (share.data.locked || (!resource && !manga && !anime)) return <Unlock token={token} />;
  if (share.data.r18 && !adult) return <AgeCheck onConfirm={confirmAdult} />;
  if (manga)
    return (
      <SharedSeries token={token} series={manga} expiresAt={share.data.expiresAt} sharedBy={share.data.sharedBy} />
    );
  if (anime)
    return <SharedWork token={token} work={anime} expiresAt={share.data.expiresAt} sharedBy={share.data.sharedBy} />;
  return (
    <Shell>
      <SharedResource
        token={token}
        resource={resource!}
        expiresAt={share.data.expiresAt}
        sharedBy={share.data.sharedBy}
      />
    </Shell>
  );
}

/** A link that is gone, expired or stopped. */
export function Unusable() {
  return (
    <AuthLayout title={m.link_unusable()} intro={m.share_unusable_intro()}>
      {null}
    </AuthLayout>
  );
}

function Shell({ children }: { children: ReactNode }) {
  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-8 pt-6 pb-24 md:pt-8')}>
      <Logo />
      {children}
    </main>
  );
}

/** Before what is marked R18, the visitor says they are an adult. */
export function AgeCheck({ onConfirm }: { onConfirm: () => void }) {
  return (
    <AuthLayout title={m.share_r18_title()} intro={m.share_r18_intro()}>
      <Button className="h-11" onClick={onConfirm}>
        {m.share_r18_confirm()}
      </Button>
    </AuthLayout>
  );
}

export function Unlock({ token }: { token: string }) {
  const [password, setPassword] = useState('');
  const queryClient = useQueryClient();
  const unlock = $api.useMutation('post', '/s/{token}/unlock', {
    onSuccess: () => invalidatePaths(queryClient, '/s/'),
    // The link went while the form was open: the page says so instead.
    onError: (err) => {
      if (errorStatus(err) === 404) void invalidatePaths(queryClient, '/s/');
    },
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
          autoComplete="off"
          autoFocus
          maxLength={64}
          value={password}
          onValueChange={(value) => {
            setPassword(value);
            // A new try: the last one's refusal no longer applies.
            if (unlock.isError) unlock.reset();
          }}
          error={unlock.isError ? errorMessage(unlock.error) : undefined}
        />
        <Button type="submit" className="h-11" disabled={unlock.isPending || !password}>
          {unlock.isPending ? m.code_checking() : m.share_open()}
        </Button>
      </form>
    </AuthLayout>
  );
}
