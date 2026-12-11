import { buttonVariants } from '@/components/ui/button';
import { useTitle } from '@/components/ui/use-title';
import { Link } from '@tanstack/react-router';
import { useDeferredValue } from 'react';
import { $api, type Category, type ResourceCard, type User } from '@/api/client';
import { chip } from '@/components/ui/pills';
import { cn } from '@/lib/cn';
import { formatBytes, formatWhen } from '@/lib/format';
import { categories, categoryLabel } from './categories';
import { Cover, coverURL } from './Cover';
import { m } from '@/paraglide/messages';

export type ResourceSort = 'newest' | 'popular' | 'title';

type ResourcesPageProps = {
  user: User;
  category: Category | undefined;
  q: string;
  sort: ResourceSort;
  onSearch: (next: { category?: Category | undefined; q?: string; sort?: ResourceSort }) => void;
};

const sorts: { value: ResourceSort; label: () => string }[] = [
  { value: 'newest', label: m.resources_sort_newest },
  { value: 'popular', label: m.resources_sort_popular },
  { value: 'title', label: m.resources_sort_title },
];

/** The card wall: every published resource, by category, with a search box. */
export function ResourcesPage({ user, category, q, sort, onSearch }: ResourcesPageProps) {
  useTitle(m.nav_resources());
  const deferredQ = useDeferredValue(q);
  const list = $api.useQuery(
    'get',
    '/resources',
    { params: { query: { category, q: deferredQ.trim() || undefined, sort } } },
    { placeholderData: (prev) => prev },
  );
  const counts = list.data?.counts;
  const total = counts ? counts.software + counts.book + counts.music + counts.other : undefined;
  const canUpload = user.role === 'admin' || user.canUpload;

  return (
    <main className="mx-auto flex max-w-[1320px] flex-col gap-7 px-5 pt-6 pb-24 md:px-10 md:pt-8">
      <div className="flex flex-wrap items-end gap-4">
        <h1 className="flex-1 text-[28px] font-bold tracking-tight">{m.resources_title()}</h1>
        <input
          type="search"
          aria-label={m.resources_search()}
          placeholder={m.resources_search_placeholder()}
          value={q}
          onChange={(e) => onSearch({ q: e.target.value })}
          className="h-10 w-full rounded-full sm:w-64 sm:max-w-full border border-border bg-card px-4 outline-none placeholder:text-faint-foreground focus:border-primary"
        />
        {canUpload && (
          <Link to="/resources/mine" className={buttonVariants({ variant: 'outline' })}>
            {m.mine_title()}
          </Link>
        )}
        {canUpload && (
          <Link to="/resources/new" className={buttonVariants()}>
            {user.role === 'admin' ? m.new_resource_admin() : m.new_resource_friend()}
          </Link>
        )}
      </div>

      {(list.data?.myPending ?? 0) > 0 && (
        <Link
          to="/resources/mine"
          className="rounded-xl border border-primary/30 bg-primary/10 px-4 py-3 text-foreground hover:bg-primary/15"
        >
          {m.resources_my_pending({ count: list.data?.myPending ?? 0 })}
        </Link>
      )}

      <div className="flex items-center gap-3">
        <nav
          aria-label={m.resource_category()}
          className="flex min-w-0 flex-1 gap-2 overflow-x-auto [scrollbar-width:none] md:flex-wrap"
        >
          {[
            { value: undefined, label: m.resources_all(), count: total },
            ...categories.map((c) => ({ ...c, count: counts?.[c.value] })),
          ].map((c) => {
            const on = c.value === category;
            return (
              <button
                key={c.label}
                type="button"
                aria-current={on ? 'page' : undefined}
                onClick={() => onSearch({ category: c.value })}
                className={chip(on)}
              >
                {c.label}
                {c.count !== undefined && (
                  <span className={cn('text-[12px] tabular-nums', on ? 'opacity-70' : 'text-subtle-foreground')}>
                    {c.count}
                  </span>
                )}
              </button>
            );
          })}
        </nav>
        <select
          aria-label={m.resources_sort()}
          value={sort}
          onChange={(e) => onSearch({ sort: e.target.value as ResourceSort })}
          className="h-9 cursor-pointer rounded-full border border-border bg-card px-3 text-[14px] outline-none focus:border-primary"
        >
          {sorts.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label()}
            </option>
          ))}
        </select>
      </div>

      {list.isError ? (
        <p role="alert" className="text-primary">
          {m.resources_unreadable()}
        </p>
      ) : list.data && list.data.resources.length === 0 ? (
        <p className="py-16 text-center text-subtle-foreground">
          {q.trim() ? m.resources_not_found({ query: q.trim() }) : m.resources_empty()}
        </p>
      ) : (
        <ul className="grid grid-cols-1 gap-4 sm:grid-cols-[repeat(auto-fill,minmax(260px,1fr))] sm:gap-5">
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
  return [
    categoryLabel(r.category),
    formatBytes(r.sizeBytes),
    m.resource_file_count({ count: r.fileCount }),
    formatWhen(when),
  ].join(' · ');
}

function Card({ resource: r }: { resource: ResourceCard }) {
  return (
    <Link
      to="/resources/$id"
      params={{ id: r.id }}
      className="group flex h-full flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-card transition hover:-translate-y-0.5 hover:shadow-lift"
    >
      <Cover src={coverURL(r)} category={r.category} className="rounded-none" />
      <div className="flex flex-col gap-1 p-4">
        <span className="line-clamp-2 font-semibold">{r.title}</span>
        <span className="text-[13px] text-subtle-foreground">{metaLine(r)}</span>
      </div>
    </Link>
  );
}
