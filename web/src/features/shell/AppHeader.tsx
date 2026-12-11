import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { api, type User } from '@/api/client';
import { statusQuery } from '@/api/queries';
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

const navLink = 'text-fg-subtle hover:text-fg data-[status=active]:font-semibold data-[status=active]:text-fg';

export function AppHeader({ user }: { user: User }) {
  const status = useQuery(statusQuery);
  const origin = status.data?.origin ?? 'public';
  const showAdmin = user.role === 'admin' && origin !== 'public';

  return (
    <header className="mx-auto flex h-[72px] max-w-[1240px] items-center gap-9 px-6 md:px-12">
      <Link to={canWatchAnime(user) ? '/' : '/resources'} className="text-xl font-bold tracking-tight">
        hako
      </Link>
      <nav aria-label={m.nav_main()} className="flex flex-1 gap-6">
        {canWatchAnime(user) && (
          <Link to="/" activeOptions={{ exact: true }} className={navLink}>
            {m.nav_anime()}
          </Link>
        )}
        <Link to="/resources" className={navLink}>
          {m.nav_resources()}
        </Link>
        {showAdmin && (
          <Link to="/admin" className={navLink}>
            {m.nav_admin()}
          </Link>
        )}
      </nav>
      {showAdmin && (
        <span className="hidden rounded-full bg-surface px-2.5 py-1 text-xs text-fg-muted sm:inline">
          {originLabel[origin]}
        </span>
      )}
      <AccountMenu user={user} />
    </header>
  );
}

function AccountMenu({ user }: { user: User }) {
  const [open, setOpen] = useState(false);
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  const logout = async () => {
    await api.POST('/auth/logout');
    queryClient.clear();
    await navigate({ to: '/login' });
  };

  return (
    <div className="relative">
      <button
        type="button"
        aria-label={m.nav_account_menu({ name: user.displayName })}
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="grid size-8 cursor-pointer place-items-center rounded-full bg-avatar font-semibold text-on-avatar"
      >
        {initial(user.displayName)}
      </button>
      <div
        className={cn(
          'absolute top-10 right-0 z-10 w-48 flex-col rounded-lg border border-line bg-bg p-1 shadow-lg',
          open ? 'flex' : 'hidden',
        )}
      >
        <span className="px-3 py-2 text-fg-subtle">{user.displayName}</span>
        <Link to="/account" onClick={() => setOpen(false)} className="rounded-md px-3 py-2 hover:bg-hover">
          {m.nav_account()}
        </Link>
        <button
          type="button"
          onClick={() => void logout()}
          className="cursor-pointer rounded-md px-3 py-2 text-left hover:bg-hover"
        >
          {m.nav_logout()}
        </button>
      </div>
    </div>
  );
}
