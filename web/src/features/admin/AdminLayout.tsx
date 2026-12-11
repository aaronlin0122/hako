import { useQuery } from '@tanstack/react-query';
import { useTitle } from '@/components/ui/use-title';
import { Link, Outlet } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

/** A number beside a place; accent when it needs the admin. */
function Badge({ count, urgent }: { count: number; urgent?: boolean }) {
  if (count <= 0) return null;
  return (
    <span
      className={cn(
        'ml-auto min-w-5 rounded-full px-1.5 py-0.5 text-center text-[11px] font-semibold tabular-nums',
        urgent ? 'bg-primary text-primary-foreground' : 'bg-accent text-muted-foreground',
      )}
    >
      {count}
    </span>
  );
}

// One look for the sidebar on wide screens and the chips on phones.
const place = cn(
  'flex shrink-0 items-center gap-2 rounded-full px-3.5 py-1.5 whitespace-nowrap text-muted-foreground hover:bg-accent hover:text-foreground',
  'data-[status=active]:bg-foreground data-[status=active]:text-background',
  'lg:rounded-lg lg:px-3 lg:py-2 lg:data-[status=active]:bg-muted lg:data-[status=active]:font-semibold lg:data-[status=active]:text-foreground',
);

function Group({ label }: { label: string }) {
  return (
    <span className="hidden px-3 pt-5 pb-1 text-[12px] font-medium tracking-wide text-subtle-foreground lg:block">
      {label}
    </span>
  );
}

export function AdminLayout() {
  useTitle(m.nav_admin());
  // Looked at on every admin page, so things dropped into the library and
  // what needs the admin show up wherever they are.
  const inbox = useQuery({ ...$api.queryOptions('get', '/admin/inbox'), staleTime: 30_000 });
  const toSort = inbox.data?.entries.filter((e) => !e.skipped).length ?? 0;
  const attention = useQuery({ ...$api.queryOptions('get', '/admin/attention'), staleTime: 30_000 });
  const items = attention.data?.items ?? [];
  const toReview = items.find((a) => a.kind === 'reviews_waiting')?.count ?? 0;
  const failedJobs = items.find((a) => a.kind === 'jobs_failed')?.count ?? 0;

  return (
    <div className="mx-auto flex max-w-[1320px] flex-col gap-6 px-5 pt-5 pb-24 md:px-10 lg:flex-row lg:gap-10 lg:pt-8">
      <nav
        aria-label={m.nav_admin()}
        className="-mx-5 flex gap-1.5 overflow-x-auto px-5 pb-1 [scrollbar-width:none] lg:sticky lg:top-24 lg:mx-0 lg:w-52 lg:shrink-0 lg:flex-col lg:gap-0.5 lg:self-start lg:overflow-visible lg:px-0"
      >
        <Link to="/admin" activeOptions={{ exact: true }} className={place}>
          {m.admin_tab_overview()}
          <Badge count={items.length} urgent />
        </Link>
        <Group label={m.admin_group_content()} />
        <Link to="/admin/anime" className={place}>
          {m.admin_tab_anime()}
        </Link>
        <Link to="/admin/resources" className={place}>
          {m.admin_tab_resources()}
        </Link>
        <Link to="/admin/inbox" className={place}>
          {m.admin_tab_inbox()}
          <Badge count={toSort} />
        </Link>
        <Link to="/admin/review" className={place}>
          {m.admin_tab_review()}
          <Badge count={toReview} urgent />
        </Link>
        <Group label={m.admin_group_people()} />
        <Link to="/admin/users" className={place}>
          {m.admin_tab_users()}
        </Link>
        <Link to="/admin/activity" className={place}>
          {m.admin_tab_activity()}
        </Link>
        <Group label={m.admin_group_system()} />
        <Link to="/admin/tasks" className={place}>
          {m.admin_tab_tasks()}
          <Badge count={failedJobs} urgent />
        </Link>
        <Link to="/admin/settings" className={place}>
          {m.admin_tab_settings()}
        </Link>
      </nav>
      <main className="min-w-0 flex-1">
        <Outlet />
      </main>
    </div>
  );
}
