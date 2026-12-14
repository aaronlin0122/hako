import type { QueryClient } from '@tanstack/react-query';
import { createRootRouteWithContext, Outlet } from '@tanstack/react-router';
import { NavProgress } from '@/features/shell/NavProgress';
import { NotFound } from '@/features/shell/RouteError';

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: function Root() {
    return (
      <>
        <NavProgress />
        <Outlet />
      </>
    );
  },
  notFoundComponent: NotFound,
});
