import { createFileRoute, Outlet } from '@tanstack/react-router';
import { requireLogin } from '@/features/auth/guard';
import { AppHeader, MobileNav } from '@/features/shell/AppHeader';
import { NewVersionBar } from '@/features/shell/NewVersionBar';

export const Route = createFileRoute('/_app')({
  beforeLoad: ({ context, location }) => requireLogin(context.queryClient, location.href),
  component: function AppShell() {
    const { user } = Route.useRouteContext();
    return (
      <div className="min-h-dvh pb-20 md:pb-0">
        <AppHeader user={user} />
        <NewVersionBar />
        <Outlet />
        <MobileNav user={user} />
      </div>
    );
  },
});
