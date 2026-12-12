import { useQueryErrorResetBoundary } from '@tanstack/react-query';
import { SearchParamError, useLocation, useRouter, type ErrorComponentProps } from '@tanstack/react-router';
import { useCallback, useEffect } from 'react';
import { errorMessage, errorStatus } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { Logo } from '@/components/ui/logo';
import { m } from '@/paraglide/messages';

/** A page that could not load: what went wrong, a retry and the way home. */
export function RouteError({ error, reset }: ErrorComponentProps) {
  const router = useRouter();
  const queries = useQueryErrorResetBoundary();
  const status = errorStatus(error);
  const missing = status === 404;
  // A resource page goes back to the resources, where the next one is, and
  // an episode to its work; any other page goes home.
  const pathname = useLocation({ select: (l) => l.pathname });
  // Not when the work itself is gone: its page would be missing too.
  const workGone = typeof error === 'object' && error !== null && 'code' in error && error.code === 'work_not_found';
  const work = workGone ? undefined : /^\/watch\/(\d+)\//.exec(pathname)?.[1];
  const way = pathname.startsWith('/resources/')
    ? { href: '/resources', label: m.not_found_resources() }
    : work
      ? { href: `/works/${work}`, label: m.player_back_to_work() }
      : { href: '/', label: m.not_found_home() };
  // Not reached at all, or a proxy saying hako is away: it is likely
  // restarting, after an update or a reboot. A failed fetch is a TypeError;
  // any other Error is a fault in the page, which waiting will not mend.
  const unreached = status === undefined && !(error instanceof Error && !(error instanceof TypeError));
  const away = unreached || status === 502 || status === 503 || status === 504;
  const retry = useCallback(() => {
    queries.reset();
    reset();
    void router.invalidate();
  }, [queries, reset, router]);
  // An address with a query the page cannot read, typed or cut short:
  // open the page without it.
  const badQuery = error instanceof SearchParamError;
  useEffect(() => {
    if (badQuery) window.location.replace(window.location.pathname);
  }, [badQuery]);
  // Look for hako every few seconds, and load the page again once it answers.
  useEffect(() => {
    if (!away || badQuery) return;
    const timer = setInterval(() => {
      fetch('/api/system/status', { cache: 'no-store' }).then(
        (r) => r.ok && retry(),
        () => {},
      );
    }, 3000);
    return () => clearInterval(timer);
  }, [away, badQuery, retry]);
  if (badQuery) return null;
  return (
    <main id="main" className="mx-auto flex max-w-[560px] flex-col items-start gap-3 px-6 pt-24 pb-24">
      <h1 className="text-[28px] font-bold">{missing ? m.not_found_title() : m.route_error_title()}</h1>
      <p className="text-muted-foreground">{errorMessage(error)}</p>
      {away && <p className="text-[13px] text-subtle-foreground">{m.route_error_waiting()}</p>}
      <div className="mt-3 flex gap-2.5">
        {!missing && <Button onClick={retry}>{m.common_retry()}</Button>}
        <a href={way.href} className={buttonVariants({ variant: missing ? 'default' : 'outline' })}>
          {way.label}
        </a>
      </div>
    </main>
  );
}

/** An address no page answers. It shows outside the app's header, so it carries the logo. */
export function NotFound() {
  return (
    <main id="main" className="mx-auto flex max-w-[560px] flex-col items-start gap-3 px-6 pt-24 pb-24">
      <Logo className="mb-6" />
      <h1 className="text-[28px] font-bold">{m.not_found_title()}</h1>
      <p className="text-muted-foreground">{m.not_found_body()}</p>
      <a href="/" className={`mt-3 ${buttonVariants()}`}>
        {m.not_found_home()}
      </a>
    </main>
  );
}
