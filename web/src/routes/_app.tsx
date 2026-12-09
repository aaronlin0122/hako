import { createFileRoute, Outlet } from '@tanstack/react-router';
import { requireLogin } from '@/features/auth/guard';
import { AppHeader } from '@/features/shell/AppHeader';

export const Route = createFileRoute('/_app')({
  beforeLoad: ({ context, location }) => requireLogin(context.queryClient, location.href),
  component: function AppShell() {
    const { user } = Route.useRouteContext();
    return (
      <>
        <AppHeader user={user} />
        <Outlet />
      </>
    );
  },
});
