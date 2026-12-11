import { useQuery } from '@tanstack/react-query';
import { Link, Outlet } from '@tanstack/react-router';
import { $api } from '@/api/client';

const tab =
  '-mb-px border-b-2 border-transparent pt-2.5 pb-3 text-fg-subtle hover:text-fg data-[status=active]:border-fg data-[status=active]:font-semibold data-[status=active]:text-fg';

export function AdminLayout() {
  // Looked at on every admin page, so things dropped into the library show
  // up without opening 待整理.
  const inbox = useQuery({ ...$api.queryOptions('get', '/admin/inbox'), staleTime: 30_000 });
  const toSort = inbox.data?.entries.filter((e) => !e.skipped).length ?? 0;
  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-8 px-6 pt-2 pb-24 md:px-12">
      <nav aria-label="後台" className="flex flex-wrap gap-7 border-b border-line">
        <Link to="/admin/import" className={tab}>
          匯入動漫
        </Link>
        <Link to="/admin/resources" className={tab}>
          加入資源
        </Link>
        <Link to="/admin/inbox" className={tab}>
          待整理
          {toSort > 0 && (
            <span className="ml-1.5 rounded-full bg-surface px-1.5 py-0.5 text-[12px] font-medium text-fg-muted tabular-nums">
              {toSort}
            </span>
          )}
        </Link>
        <Link to="/admin/review" className={tab}>
          待審核
        </Link>
        <Link to="/admin/users" className={tab}>
          使用者
        </Link>
        <Link to="/admin/activity" className={tab}>
          紀錄
        </Link>
        <Link to="/admin/settings" className={tab}>
          設定
        </Link>
      </nav>
      <Outlet />
    </main>
  );
}
