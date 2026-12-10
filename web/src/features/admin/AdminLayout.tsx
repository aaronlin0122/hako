import { Link, Outlet } from '@tanstack/react-router';

const tab =
  '-mb-px border-b-2 border-transparent pt-2.5 pb-3 text-fg-subtle hover:text-fg data-[status=active]:border-fg data-[status=active]:font-semibold data-[status=active]:text-fg';

export function AdminLayout() {
  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-8 px-6 pt-2 pb-24 md:px-12">
      <nav aria-label="後台" className="flex flex-wrap gap-7 border-b border-line">
        <Link to="/admin/import" className={tab}>
          匯入動漫
        </Link>
        <Link to="/admin/resources" className={tab}>
          加入資源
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
