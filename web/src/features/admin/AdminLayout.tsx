import { useQuery } from '@tanstack/react-query';
import { Link, Outlet } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

const tab =
  '-mb-px border-b-2 border-transparent pt-2.5 pb-3 text-fg-subtle hover:text-fg data-[status=active]:border-fg data-[status=active]:font-semibold data-[status=active]:text-fg';

/** A number beside a tab; accent when it needs the admin. */
function Badge({ count, urgent }: { count: number; urgent?: boolean }) {
  if (count <= 0) return null;
  return (
    <span
      className={cn(
        'ml-1.5 rounded-full px-1.5 py-0.5 text-[12px] font-medium tabular-nums',
        urgent ? 'bg-accent text-on-primary' : 'bg-surface text-fg-muted',
      )}
    >
      {count}
    </span>
  );
}

export function AdminLayout() {
  // Looked at on every admin page, so things dropped into the library and
  // what needs the admin show up wherever they are.
  const inbox = useQuery({ ...$api.queryOptions('get', '/admin/inbox'), staleTime: 30_000 });
  const toSort = inbox.data?.entries.filter((e) => !e.skipped).length ?? 0;
  const attention = useQuery({ ...$api.queryOptions('get', '/admin/attention'), staleTime: 30_000 });
  const items = attention.data?.items ?? [];
  const toReview = items.find((a) => a.kind === 'reviews_waiting')?.count ?? 0;
  const failedJobs = items.find((a) => a.kind === 'jobs_failed')?.count ?? 0;
  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-8 px-6 pt-2 pb-24 md:px-12">
      <nav aria-label={m.nav_admin()} className="flex flex-wrap gap-x-7 border-b border-line">
        <Link to="/admin" activeOptions={{ exact: true }} className={tab}>
          {m.admin_tab_overview()}
          <Badge count={items.length} urgent />
        </Link>
        <Link to="/admin/anime" className={tab}>
          {m.admin_tab_anime()}
        </Link>
        <Link to="/admin/resources" className={tab}>
          {m.admin_tab_resources()}
        </Link>
        <Link to="/admin/inbox" className={tab}>
          {m.admin_tab_inbox()}
          <Badge count={toSort} />
        </Link>
        <Link to="/admin/review" className={tab}>
          {m.admin_tab_review()}
          <Badge count={toReview} urgent />
        </Link>
        <Link to="/admin/users" className={tab}>
          {m.admin_tab_users()}
        </Link>
        <Link to="/admin/tasks" className={tab}>
          {m.admin_tab_tasks()}
          <Badge count={failedJobs} urgent />
        </Link>
        <Link to="/admin/activity" className={tab}>
          {m.admin_tab_activity()}
        </Link>
        <Link to="/admin/settings" className={tab}>
          {m.admin_tab_settings()}
        </Link>
      </nav>
      <Outlet />
    </main>
  );
}
