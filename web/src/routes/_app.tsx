import { createFileRoute, Outlet, redirect } from '@tanstack/react-router';
import { meQuery, statusQuery } from '@/api/queries';
import { AppHeader } from '@/features/shell/AppHeader';

export const Route = createFileRoute('/_app')({
  beforeLoad: async ({ context, location }) => {
    const status = await context.queryClient.ensureQueryData(statusQuery);
    if (status.setupRequired) throw redirect({ to: '/setup' });
    const user = await context.queryClient.ensureQueryData(meQuery);
    if (!user) throw redirect({ to: '/login', search: { redirect: location.href } });
    return { user, origin: status.origin };
  },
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
