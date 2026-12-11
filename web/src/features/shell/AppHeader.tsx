import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useCallback, useRef, useState } from 'react';
import { api, type User } from '@/api/client';
import { statusQuery } from '@/api/queries';
import { Logo } from '@/components/ui/logo';
import { IconAdmin, IconAnime, IconBox, IconLogout, IconSearch, IconUser } from '@/components/ui/icons';
import { useDismiss } from '@/components/ui/use-dismiss';
import { SearchDialog, useSearchHotkey } from '@/features/search/SearchDialog';
import { canWatchAnime } from '@/features/auth/guard';
import { cn } from '@/lib/cn';
import { initial } from '@/lib/text';
import { m } from '@/paraglide/messages';

const originLabel = {
  loopback: m.origin_loopback(),
  lan: m.origin_lan(),
  tailscale: m.origin_tailscale(),
  public: '',
} as const;

const navLink =
  'rounded-full px-3.5 py-1.5 text-subtle-foreground transition-colors hover:text-foreground data-[status=active]:bg-muted data-[status=active]:font-semibold data-[status=active]:text-foreground';

function useShell(user: User) {
  const status = useQuery(statusQuery);
  const origin = status.data?.origin ?? 'public';
  return { origin, anime: canWatchAnime(user), admin: user.role === 'admin' && origin !== 'public' };
}

/** The top bar: the name, where to go, and the account. */
export function AppHeader({ user }: { user: User }) {
  const { origin, anime, admin } = useShell(user);
  return (
    <header className="sticky top-0 z-30 border-b border-border-soft bg-background/80 backdrop-blur-xl">
      <div className="mx-auto flex h-16 max-w-[1320px] items-center gap-6 px-5 md:px-10">
        <Link to={anime ? '/' : '/resources'}>
          <Logo />
        </Link>
        <nav aria-label={m.nav_main()} className="hidden flex-1 gap-1 md:flex">
          {anime && (
            <Link to="/" activeOptions={{ exact: true }} className={navLink}>
              {m.nav_anime()}
            </Link>
          )}
          <Link to="/resources" className={navLink}>
            {m.nav_resources()}
          </Link>
          {admin && (
            <Link to="/admin" className={navLink}>
              {m.nav_admin()}
            </Link>
          )}
        </nav>
        <span className="flex-1 md:hidden" />
        <SearchButton />
        {admin && (
          <span className="hidden rounded-full border border-border px-2.5 py-1 text-xs text-subtle-foreground sm:inline">
            {originLabel[origin]}
          </span>
        )}
        <AccountMenu user={user} />
      </div>
    </header>
  );
}

const tab =
  'flex flex-1 flex-col items-center gap-0.5 pt-2 pb-1.5 text-[11px] text-subtle-foreground data-[status=active]:text-primary';

/** On a phone, the main places sit under the thumb. */
export function MobileNav({ user }: { user: User }) {
  const { anime, admin } = useShell(user);
  return (
    <nav
      aria-label={m.nav_main()}
      className="fixed inset-x-0 bottom-0 z-30 flex border-t border-border-soft bg-background/95 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl md:hidden"
    >
      {anime && (
        <Link to="/" activeOptions={{ exact: true }} className={tab}>
          <IconAnime size={22} />
          {m.nav_anime()}
        </Link>
      )}
      <Link to="/resources" className={tab}>
        <IconBox size={22} />
        {m.nav_resources()}
      </Link>
      {admin && (
        <Link to="/admin" className={tab}>
          <IconAdmin size={22} />
          {m.nav_admin()}
        </Link>
      )}
      <Link to="/account" className={tab}>
        <IconUser size={22} />
        {m.nav_me()}
      </Link>
    </nav>
  );
}

/** The way into search: a box-like button on wide screens, an icon on phones; also Ctrl+K and "/". */
function SearchButton() {
  const [open, setOpen] = useState(false);
  useSearchHotkey(useCallback(() => setOpen(true), []));
  return (
    <>
      <button
        type="button"
        aria-keyshortcuts="Control+K"
        onClick={() => setOpen(true)}
        className="flex h-9 cursor-pointer items-center gap-2 rounded-full text-subtle-foreground transition-colors hover:text-foreground max-md:w-9 max-md:justify-center md:w-56 md:border md:border-border md:bg-card md:px-3"
      >
        <IconSearch size={18} />
        <span className="flex-1 text-left text-[14px] max-md:sr-only">{m.search_title()}</span>
        <kbd aria-hidden className="hidden rounded border border-border px-1.5 text-[11px] md:inline">
          Ctrl K
        </kbd>
      </button>
      <SearchDialog open={open} onClose={() => setOpen(false)} />
    </>
  );
}

function AccountMenu({ user }: { user: User }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  const close = useCallback(() => setOpen(false), []);
  useDismiss(ref, open, close);

  const logout = async () => {
    await api.POST('/auth/logout');
    queryClient.clear();
    await navigate({ to: '/login' });
  };

  const item = 'flex items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-accent';
  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-label={m.nav_account_menu({ name: user.displayName })}
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="grid size-9 cursor-pointer place-items-center rounded-full bg-avatar font-semibold text-on-avatar ring-primary/40 transition hover:ring-2"
      >
        {initial(user.displayName)}
      </button>
      <div
        className={cn(
          'absolute top-11 right-0 z-40 w-56 flex-col rounded-xl border border-border bg-card p-1.5 shadow-lift',
          open ? 'flex' : 'hidden',
        )}
      >
        <div className="flex flex-col px-3 pt-2 pb-2.5">
          <span className="font-semibold">{user.displayName}</span>
          <span className="text-[13px] text-subtle-foreground">{user.username}</span>
        </div>
        <div className="my-1 border-t border-border-soft" />
        <Link to="/account" onClick={() => setOpen(false)} className={item}>
          <IconUser size={18} className="text-subtle-foreground" />
          {m.nav_account()}
        </Link>
        <button type="button" onClick={() => void logout()} className={cn(item, 'cursor-pointer')}>
          <IconLogout size={18} className="text-subtle-foreground" />
          {m.nav_logout()}
        </button>
      </div>
    </div>
  );
}
