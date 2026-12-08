import type { QueryClient } from '@tanstack/react-query';
import { createRootRouteWithContext, Outlet } from '@tanstack/react-router';

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: Outlet,
  notFoundComponent: () => (
    <main className="mx-auto flex max-w-[560px] flex-col gap-2 px-6 pt-24">
      <h1 className="text-[28px] font-bold">找不到這一頁</h1>
      <a href="/" className="text-fg-muted underline underline-offset-4 hover:text-fg">
        回首頁
      </a>
    </main>
  ),
});
