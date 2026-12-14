import { useQueryClient } from '@tanstack/react-query';
import { Outlet, useMatchRoute, useNavigate } from '@tanstack/react-router';
import { History, KeyRound, Link2, MonitorSmartphone, UserRound, LogOut } from 'lucide-react';
import { Suspense } from 'react';
import { $api, errorMessage, type User } from '@/api/client';
import { BackLink } from '@/components/ui/back-link';
import { Button } from '@/components/ui/button';
import { pageFrame } from '@/components/ui/page';
import { NavMenu, SideNav, type NavGroup } from '@/components/ui/side-nav';
import { useTitle } from '@/components/ui/use-title';
import { canUse } from '@/features/auth/guard';
import { forgetRecentHits } from '@/features/search/recent';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';

/** The account's pages, as the side list and the phone menu show them. */
function accountPlaces(user: User): NavGroup[] {
  return [
    {
      places: [
        { to: '/account', label: m.account_tab_profile(), icon: UserRound, exact: true },
        ...(canUse(user, 'anime')
          ? [{ to: '/account/history' as const, label: m.history_title(), icon: History }]
          : []),
        { to: '/account/shares', label: m.my_shares_title(), icon: Link2 },
        { to: '/account/security', label: m.account_tab_security(), icon: KeyRound },
        { to: '/account/devices', label: m.account_devices(), icon: MonitorSmartphone },
      ],
    },
  ];
}

/*
 * Like the admin's pages: a wide screen keeps the account's pages down the
 * side; on a phone 個人資料 lists them, and every other page leads back.
 */
export function AccountLayout({ user }: { user: User }) {
  const matchRoute = useMatchRoute();
  const groups = accountPlaces(user);
  const onProfile = Boolean(matchRoute({ to: '/account' }));
  const page = groups[0]!.places.find((p) => p.to !== '/account' && matchRoute({ to: p.to, fuzzy: true }));
  // A parent's effects run after its children's, so the page's name is set here.
  useTitle(page?.label ?? m.account_tab_profile(), m.nav_account());
  return (
    <div className={cn(pageFrame, 'flex flex-col gap-4 pt-5 pb-24 lg:flex-row lg:gap-10 lg:pt-8')}>
      <aside className="sticky top-24 flex w-52 shrink-0 flex-col gap-4 self-start max-lg:hidden">
        <Who user={user} className="px-3" />
        <SideNav label={m.nav_account()} groups={groups} />
        <LogoutButton className="mx-3 w-fit" />
      </aside>
      <main id="main" className="min-w-0 flex-1">
        {/* Inside main: no content outside a landmark, and skipping to the page lands on it. */}
        {!onProfile && (
          <div className="mb-4 flex lg:hidden">
            <BackLink to="/account">{m.account_title()}</BackLink>
          </div>
        )}
        <Suspense>
          <Outlet />
        </Suspense>
      </main>
    </div>
  );
}

/** Whose account this is: their name, and the username they log in with. */
function Who({ user, className }: { user: User; className?: string }) {
  return (
    <div className={cn('flex min-w-0 flex-col', className)}>
      <span className="truncate font-semibold">{user.displayName}</span>
      <span className="truncate text-[13px] text-subtle-foreground">{user.username}</span>
    </div>
  );
}

/** On a phone, the top of 個人資料: whose account, a way out, and the account's other pages. */
export function AccountMenu({ user }: { user: User }) {
  const groups = accountPlaces(user).map((g) => ({ ...g, places: g.places.filter((p) => p.to !== '/account') }));
  return (
    <div className="flex flex-col gap-5 lg:hidden">
      <div className="flex items-center gap-4">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <h1 className="text-[28px] font-bold tracking-tight">{m.account_title()}</h1>
          <p className="wrap-break-word text-muted-foreground">
            {m.account_who({ name: user.displayName, username: user.username })}
          </p>
        </div>
        <LogoutButton />
      </div>
      <NavMenu label={m.nav_account()} groups={groups} />
    </div>
  );
}

/** Signs this device out; a failure says so, and nothing is forgotten until it worked. */
function LogoutButton({ className }: { className?: string }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const logout = $api.useMutation('post', '/auth/logout', {
    onSuccess: async () => {
      queryClient.clear();
      forgetRecentHits();
      await navigate({ to: '/login' });
    },
  });
  return (
    <>
      <Button variant="outline" className={className} disabled={logout.isPending} onClick={() => logout.mutate({})}>
        <LogOut />
        {m.nav_logout()}
      </Button>
      {logout.isError && (
        <p role="alert" className={cn('text-[13px] text-destructive', className)}>
          {errorMessage(logout.error)}
        </p>
      )}
    </>
  );
}
