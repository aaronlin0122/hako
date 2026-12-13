import { Outlet, useMatchRoute } from '@tanstack/react-router';
import { pageFrame } from '@/components/ui/page';
import { cn } from 'cn';
import { Suspense } from 'react';
import { BackLink } from '@/components/ui/back-link';
import { useTitle } from '@/components/ui/use-title';
import { m } from '@/paraglide/messages';
import { AdminSidebar, useAdminPageName } from './AdminNav';

/*
 * A wide screen keeps the admin's pages down the side. A phone has no room
 * for them: 後台 itself lists them, and every other admin page leads back.
 */
export function AdminLayout() {
  // A parent's effects run after its children's, so the page's name is set here.
  useTitle(useAdminPageName(), m.nav_admin());
  const onOverview = Boolean(useMatchRoute()({ to: '/admin' }));

  return (
    <div className={cn(pageFrame, 'flex flex-col gap-4 pt-5 pb-24 lg:flex-row lg:gap-10 lg:pt-8')}>
      <AdminSidebar className="sticky top-24 w-52 shrink-0 self-start max-lg:hidden" />
      {!onOverview && (
        <BackLink to="/admin" className="lg:hidden">
          {m.nav_admin()}
        </BackLink>
      )}
      <main id="main" className="min-w-0 flex-1">
        {/* Data a page fetches as it draws hides only the page, never the side list. */}
        <Suspense>
          <Outlet />
        </Suspense>
      </main>
    </div>
  );
}
