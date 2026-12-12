import { createFileRoute, Outlet } from '@tanstack/react-router';
import { Suspense } from 'react';
import { requireLogin } from '@/features/auth/guard';
import { AppHeader, MobileNav } from '@/features/shell/AppHeader';
import { NewVersionBar } from '@/features/shell/NewVersionBar';
import { SkipLink } from '@/features/shell/SkipLink';

export const Route = createFileRoute('/_app')({
  beforeLoad: ({ context, location }) => requireLogin(context.queryClient, location.href),
  component: function AppShell() {
    const { user } = Route.useRouteContext();
    return (
      <div className="min-h-dvh pb-20 md:pb-0">
        <SkipLink />
        <AppHeader user={user} />
        <NewVersionBar />
        {/* Data a page fetches as it draws hides only the page, never the header. */}
        <Suspense>
          <Outlet />
        </Suspense>
        <MobileNav user={user} />
      </div>
    );
  },
});
