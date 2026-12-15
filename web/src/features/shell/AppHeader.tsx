import { useQuery } from '@tanstack/react-query';
import { pageFrame } from '@/components/ui/page';
import { cn } from 'cn';
import { Link } from '@tanstack/react-router';
import { useCallback, useState } from 'react';
import type { User } from '@/api/client';
import { statusQuery } from '@/api/queries';
import { Logo } from '@/components/ui/logo';
import { Button } from '@/components/ui/button';
import { BookOpen, Box, House, Music, Search, SlidersHorizontal, TvMinimalPlay, UserIcon } from 'lucide-react';
import { SearchDialog, useSearchHotkey } from '@/features/search/SearchDialog';
import { canUpload, canUse, startPage } from '@/features/auth/guard';
import { initial } from '@/lib/text';
import { m } from '@/paraglide/messages';

const navLink =
  'rounded-full px-3.5 py-1.5 pointer-coarse:py-3 text-subtle-foreground transition-colors hover:text-foreground data-[status=active]:bg-muted data-[status=active]:font-semibold data-[status=active]:text-foreground';

function useShell(user: User) {
  const status = useQuery(statusQuery);
  const origin = status.data?.origin ?? 'public';
  // A friend kept out of the resources but allowed to upload still has their uploads there.
  const resources = canUse(user, 'resources') ? '/resources' : canUpload(user) ? '/resources/mine' : undefined;
  const anime = canUse(user, 'anime');
  const manga = canUse(user, 'manga');
  return {
    music: canUse(user, 'music'),
    home: anime || manga || canUse(user, 'resources'),
    anime,
    manga,
    resources,
    // At home under a foreign name, 後台 says how to open it.
    admin: user.role === 'admin' && (origin !== 'public' || Boolean(status.data?.foreignName)),
  };
}

/** The top bar: the name, where to go, and the account. */
export function AppHeader({ user }: { user: User }) {
  const { home, anime, manga, music, resources, admin } = useShell(user);
  return (
    <header className="sticky top-0 z-30 border-b border-border-soft bg-background/80 backdrop-blur-xl">
      <div className={cn(pageFrame, 'flex h-16 items-center gap-6')}>
        <Link to={startPage(user)} className="flex items-center pointer-coarse:min-h-tap">
          <Logo />
        </Link>
        <nav aria-label={m.nav_main()} className="hidden flex-1 gap-1 md:flex">
          {home && (
            <Link to="/" activeOptions={{ exact: true }} className={navLink}>
              {m.nav_home()}
            </Link>
          )}
          {anime && (
            <Link to="/anime" className={navLink}>
              {m.nav_anime()}
            </Link>
          )}
          {manga && (
            <Link to="/manga" className={navLink}>
              {m.nav_manga()}
            </Link>
          )}
          {music && (
            <Link to="/music" className={navLink}>
              {m.nav_music()}
            </Link>
          )}
          {resources && (
            <Link to={resources} className={navLink}>
              {m.nav_resources()}
            </Link>
          )}
          {admin && (
            <Link to="/admin" className={navLink}>
              {m.nav_admin()}
            </Link>
          )}
        </nav>
        <span className="flex-1 md:hidden" />
        <SearchButton />
        <AccountLink user={user} />
      </div>
    </header>
  );
}

const tab =
  'flex flex-1 flex-col items-center gap-0.5 pt-2 pb-1.5 text-[11px] text-subtle-foreground data-[status=active]:text-primary';

/** On a phone, the main places sit under the thumb; held sideways on the player page, the bar would cover the controls and is gone. */
export function MobileNav({ user }: { user: User }) {
  const { home, anime, manga, music, resources, admin } = useShell(user);
  return (
    <nav
      aria-label={m.nav_main()}
      data-slot="mobile-nav"
      className="fixed inset-x-0 bottom-0 z-30 flex border-t border-border-soft bg-background/95 pr-[env(safe-area-inset-right)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] backdrop-blur-xl md:hidden short-landscape:[body:has([data-slot=player-frame])_&]:hidden"
    >
      {home && (
        <Link to="/" activeOptions={{ exact: true }} className={tab}>
          <House size={22} />
          {m.nav_home()}
        </Link>
      )}
      {anime && (
        <Link to="/anime" className={tab}>
          <TvMinimalPlay size={22} />
          {m.nav_anime()}
        </Link>
      )}
      {manga && (
        <Link to="/manga" className={tab}>
          <BookOpen size={22} />
          {m.nav_manga()}
        </Link>
      )}
      {music && (
        <Link to="/music" className={tab}>
          <Music size={22} />
          {m.nav_music()}
        </Link>
      )}
      {resources && (
        <Link to={resources} className={tab}>
          <Box size={22} />
          {m.nav_resources()}
        </Link>
      )}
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
        className="h-9 gap-2 px-0 font-normal text-subtle-foreground pointer-coarse:min-h-tap max-md:w-9 max-md:pointer-coarse:w-tap md:w-56 md:justify-start md:border-border md:bg-card md:px-3 md:hover:bg-card"
      >
        <Search size={18} />
        <span className="flex-1 text-left text-[14px] max-md:sr-only">{m.search_title()}</span>
        <kbd
          aria-hidden
          className="hidden rounded border border-border px-1.5 text-[11px] md:inline pointer-coarse:hidden"
        >
          {m.search_shortcut()}
        </kbd>
      </Button>
      <SearchDialog open={open} onClose={() => setOpen(false)} />
    </>
  );
}

/** The avatar: the way to the viewer's own account page. */
function AccountLink({ user }: { user: User }) {
  return (
    <Link
      to="/account"
      aria-label={m.nav_account()}
      className="grid size-9 place-items-center rounded-full bg-avatar pointer-coarse:size-tap font-semibold text-on-avatar ring-primary/40 transition hover:ring-2 data-[status=active]:ring-2"
    >
      {initial(user.displayName)}
    </Link>
  );
}
