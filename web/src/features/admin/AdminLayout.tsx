import { Link, Outlet, useMatchRoute } from '@tanstack/react-router';
import { ChevronLeft } from 'lucide-react';
import { useTitle } from '@/components/ui/use-title';
import { m } from '@/paraglide/messages';
import { AdminSidebar } from './AdminNav';

/*
 * A wide screen keeps the admin's pages down the side. A phone has no room
 * for them: 後台 itself lists them, and every other admin page leads back.
 */
export function AdminLayout() {
  useTitle(m.nav_admin());
  const onOverview = Boolean(useMatchRoute()({ to: '/admin' }));

  return (
    <div className="mx-auto flex max-w-[1320px] flex-col gap-4 px-5 pt-5 pb-24 md:px-10 lg:flex-row lg:gap-10 lg:pt-8">
      <AdminSidebar className="sticky top-24 w-52 shrink-0 self-start max-lg:hidden" />
      {!onOverview && (
        <Link
          to="/admin"
          className="-ml-1.5 flex items-center gap-0.5 self-start rounded-md py-1 pr-2 text-muted-foreground hover:text-foreground lg:hidden"
        >
          <ChevronLeft size={20} aria-hidden />
          {m.nav_admin()}
        </Link>
      )}
      <main className="min-w-0 flex-1">
        <Outlet />
      </main>
    </div>
  );
}
