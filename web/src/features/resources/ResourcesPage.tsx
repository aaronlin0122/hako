import { Link } from '@tanstack/react-router';
import { useDeferredValue } from 'react';
import { $api, type Category, type ResourceCard, type User } from '@/api/client';
import { cn } from '@/lib/cn';
import { formatBytes, formatWhen } from '@/lib/format';
import { categories, categoryLabel } from './categories';
import { Cover, coverURL } from './Cover';

type ResourcesPageProps = {
  user: User;
  category: Category | undefined;
  q: string;
  onSearch: (next: { category?: Category | undefined; q?: string }) => void;
};

const tab = 'flex items-baseline gap-1.5 -mb-px border-b-2 pt-2.5 pb-3';

/** The card wall: every published resource, by category, with a search box. */
export function ResourcesPage({ user, category, q, onSearch }: ResourcesPageProps) {
  const deferredQ = useDeferredValue(q);
  const list = $api.useQuery(
    'get',
    '/resources',
    { params: { query: { category, q: deferredQ.trim() || undefined } } },
    { placeholderData: (prev) => prev },
  );
  const counts = list.data?.counts;
  const total = counts ? counts.software + counts.book + counts.music + counts.other : undefined;
  const canUpload = user.role === 'admin' || user.canUpload;

  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-7 px-6 pt-4 pb-24 md:px-12">
      <div className="flex flex-wrap items-end gap-4">
        <h1 className="flex-1 text-[28px] font-bold">資源</h1>
        <input
          type="search"
          aria-label="搜尋資源"
          placeholder="搜尋名稱或說明"
          value={q}
          onChange={(e) => onSearch({ q: e.target.value })}
          className="h-10 w-64 max-w-full rounded-lg border border-line bg-bg px-3 outline-none placeholder:text-fg-faint focus:border-fg"
        />
        {canUpload && (
          <Link to="/resources/mine" className="h-10 content-center rounded-lg border border-line px-4 hover:bg-hover">
            我的上傳
          </Link>
        )}
        {canUpload && (
          <Link
            to="/resources/new"
            className="h-10 content-center rounded-lg bg-primary px-4 font-medium text-on-primary hover:opacity-90"
          >
            {user.role === 'admin' ? '新增資源' : '上傳'}
          </Link>
        )}
      </div>

      {(list.data?.myPending ?? 0) > 0 && (
        <Link to="/resources/mine" className="rounded-lg bg-surface px-4 py-3 text-fg-muted hover:bg-hover">
          你有 {list.data?.myPending} 個上傳在等管理員審核，核准後就會出現在這裡。
        </Link>
      )}

      <nav aria-label="分類" className="flex flex-wrap gap-7 border-b border-line">
        {[
          { value: undefined, label: '全部', count: total },
          ...categories.map((c) => ({ ...c, count: counts?.[c.value] })),
        ].map((c) => {
          const on = c.value === category;
          return (
            <button
              key={c.label}
              type="button"
              aria-current={on ? 'page' : undefined}
              onClick={() => onSearch({ category: c.value })}
              className={cn(
                tab,
                'cursor-pointer',
                on ? 'border-fg font-semibold text-fg' : 'border-transparent text-fg-subtle hover:text-fg',
              )}
            >
              {c.label}
              {c.count !== undefined && <span className="text-[13px] text-fg-faint tabular-nums">{c.count}</span>}
            </button>
          );
        })}
      </nav>

      {list.isError ? (
        <p role="alert" className="text-accent">
          讀不到資源列表。
        </p>
      ) : list.data && list.data.resources.length === 0 ? (
        <p className="py-16 text-center text-fg-subtle">{q.trim() ? `找不到「${q.trim()}」。` : '這裡還沒有東西。'}</p>
      ) : (
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(240px,1fr))] gap-x-6 gap-y-9">
          {list.data?.resources.map((r) => (
            <li key={r.id}>
              <Card resource={r} />
            </li>
          ))}
        </ul>
      )}
    </main>
  );
}

/** "電子書 · 1.2 GB · 3 個檔案 · 今天 14:20" */
export function metaLine(r: ResourceCard): string {
  const when = r.publishedAt ?? r.updatedAt;
  return [categoryLabel(r.category), formatBytes(r.sizeBytes), `${r.fileCount} 個檔案`, formatWhen(when)].join(' · ');
}

function Card({ resource: r }: { resource: ResourceCard }) {
  return (
    <Link to="/resources/$id" params={{ id: r.id }} className="group flex flex-col gap-3">
      <Cover src={coverURL(r)} category={r.category} className="transition-opacity group-hover:opacity-90" />
      <div className="flex flex-col gap-1">
        <span className="line-clamp-2 font-semibold">{r.title}</span>
        <span className="text-[13px] text-fg-subtle">{metaLine(r)}</span>
      </div>
    </Link>
  );
}
