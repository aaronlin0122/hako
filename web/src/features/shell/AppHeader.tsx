import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useCallback, useState } from 'react';
import { api, type User } from '@/api/client';
import { statusQuery } from '@/api/queries';
import { Logo } from '@/components/ui/logo';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Box, LogOut, Search, SlidersHorizontal, TvMinimalPlay, UserIcon } from 'lucide-react';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { SearchDialog, useSearchHotkey } from '@/features/search/SearchDialog';
import { canWatchAnime } from '@/features/auth/guard';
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
          <Badge variant="outline" className="hidden px-2.5 py-1 text-xs sm:inline-flex">
            {originLabel[origin]}
          </Badge>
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
          <TvMinimalPlay size={22} />
          {m.nav_anime()}
        </Link>
      )}
      <Link to="/resources" className={tab}>
        <Box size={22} />
        {m.nav_resources()}
      </Link>
      {admin && (
        <Link to="/admin" className={tab}>
          <SlidersHorizontal size={22} />
          {m.nav_admin()}
        </Link>
      )}
      <Link to="/account" className={tab}>
        <UserIcon size={22} />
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
      <Button
        variant="ghost"
        aria-keyshortcuts="Control+K"
        onClick={() => setOpen(true)}
        className="h-9 gap-2 px-0 font-normal text-subtle-foreground pointer-coarse:min-h-10 max-md:w-9 max-md:pointer-coarse:w-10 md:w-56 md:justify-start md:border-border md:bg-card md:px-3 md:hover:bg-card"
      >
        <Search size={18} />
        <span className="flex-1 text-left text-[14px] max-md:sr-only">{m.search_title()}</span>
        <kbd aria-hidden className="hidden rounded border border-border px-1.5 text-[11px] md:inline">
          Ctrl K
        </kbd>
      </Button>
      <SearchDialog open={open} onClose={() => setOpen(false)} />
    </>
  );
}

function AccountMenu({ user }: { user: User }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  const logout = async () => {
    await api.POST('/auth/logout');
    queryClient.clear();
    await navigate({ to: '/login' });
  };

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={m.nav_account_menu({ name: user.displayName })}
        className="grid size-9 cursor-pointer place-items-center rounded-full bg-avatar pointer-coarse:size-10 font-semibold text-on-avatar ring-primary/40 transition hover:ring-2 data-popup-open:ring-2"
      >
        {initial(user.displayName)}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="flex flex-col pb-2.5">
            <span className="font-semibold text-foreground">{user.displayName}</span>
            <span className="text-[13px] text-subtle-foreground">{user.username}</span>
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem render={<Link to="/account" />}>
          <UserIcon />
          {m.nav_account()}
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => void logout()}>
          <LogOut />
          {m.nav_logout()}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
