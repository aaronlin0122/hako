import { createFileRoute, Outlet } from '@tanstack/react-router';
import { Suspense } from 'react';
import { requireLogin } from '@/features/auth/guard';
import { AppHeader, MobileNav } from '@/features/shell/AppHeader';
import { NewVersionBar } from '@/features/shell/NewVersionBar';
import { MusicBar } from '@/features/music/MusicBar';
import { SkipLink } from '@/features/shell/SkipLink';

export const Route = createFileRoute('/_app')({
  beforeLoad: ({ context, location }) => requireLogin(context.queryClient, location.href),
  component: function AppShell() {
    const { user } = Route.useRouteContext();
    return (
      <div className="flex min-h-dvh flex-col pb-20 md:pb-0">
        <SkipLink />
        <AppHeader user={user} />
        <NewVersionBar />
        {/* Data a page fetches as it draws hides only the page, never the header. */}
        <div className="flex flex-1 flex-col">
          <Suspense>
            <Outlet />
          </Suspense>
        </div>
        <MusicBar />
        <MobileNav user={user} />
      </div>
    );
  },
});
