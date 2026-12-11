import { useQuery } from '@tanstack/react-query';
import { Link, Outlet } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { m } from '@/paraglide/messages';

const tab =
  '-mb-px border-b-2 border-transparent pt-2.5 pb-3 text-fg-subtle hover:text-fg data-[status=active]:border-fg data-[status=active]:font-semibold data-[status=active]:text-fg';

export function AdminLayout() {
  // Looked at on every admin page, so things dropped into the library show
  // up without opening 待整理.
  const inbox = useQuery({ ...$api.queryOptions('get', '/admin/inbox'), staleTime: 30_000 });
  const toSort = inbox.data?.entries.filter((e) => !e.skipped).length ?? 0;
  const attention = useQuery({ ...$api.queryOptions('get', '/admin/attention'), staleTime: 30_000 });
  const toHandle = attention.data?.items.length ?? 0;
  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-8 px-6 pt-2 pb-24 md:px-12">
      <nav aria-label={m.nav_admin()} className="flex flex-wrap gap-7 border-b border-line">
        <Link to="/admin/import" className={tab}>
          {m.admin_tab_import()}
        </Link>
        <Link to="/admin/resources" className={tab}>
          {m.admin_tab_resources()}
        </Link>
        <Link to="/admin/inbox" className={tab}>
          {m.admin_tab_inbox()}
          {toSort > 0 && (
            <span className="ml-1.5 rounded-full bg-surface px-1.5 py-0.5 text-[12px] font-medium text-fg-muted tabular-nums">
              {toSort}
            </span>
          )}
        </Link>
        <Link to="/admin/review" className={tab}>
          {m.admin_tab_review()}
        </Link>
        <Link to="/admin/users" className={tab}>
          {m.admin_tab_users()}
        </Link>
        <Link to="/admin/tasks" className={tab}>
          {m.admin_tab_tasks()}
          {toHandle > 0 && (
            <span className="ml-1.5 rounded-full bg-accent px-1.5 py-0.5 text-[12px] font-medium text-on-primary tabular-nums">
              {toHandle}
            </span>
          )}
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
