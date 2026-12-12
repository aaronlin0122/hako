import { Facts } from '@/components/ui/facts';
import { BookOpenText, ChevronRight, Clock } from 'lucide-react';
import { Button, buttonVariants } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Input } from '@/components/ui/input';
import { useTitle } from '@/components/ui/use-title';
import { Link } from '@tanstack/react-router';
import { useDeferredValue, useState, type ReactNode } from 'react';
import { $api, type Category, type ResourceCard, type User } from '@/api/client';
import { Pills } from '@/components/ui/pills';
import { formatBytes, formatPercent, formatWhen } from '@/lib/format';
import { canUpload, canUse } from '@/features/auth/guard';
import { AnimeGrid, findWorks, useAnimeWorks } from './AnimeList';
import { findSeries, MangaGrid, useMangaSeries } from './MangaList';
import { categories, categoryLabel } from './categories';
import { Cover, CoverThumb, coverURL } from './Cover';
import { readingResources } from './reading';
import { newSince } from './seen';
import { MoreTrigger, useBatches } from './batches';
import { Badge } from '@/components/ui/badge';
import { m } from '@/paraglide/messages';

export type ResourceSort = 'newest' | 'popular' | 'title';

/** What the page lists: a category of resources, the anime or the manga. */
export type ResourceKind = Category | 'anime' | 'manga';

type ResourcesPageProps = {
  user: User;
  category: ResourceKind | undefined;
  q: string;
  sort: ResourceSort;
  onSearch: (next: { category?: ResourceKind | undefined; q?: string; sort?: ResourceSort }) => void;
};

const sorts: { value: ResourceSort; label: () => string }[] = [
  { value: 'newest', label: m.resources_sort_newest },
  { value: 'popular', label: m.resources_sort_popular },
  { value: 'title', label: m.resources_sort_title },
];

/** The card wall: every published resource, by category, and the anime and manga, with a search box. */
export function ResourcesPage({ user, category: kind, q, sort, onSearch }: ResourcesPageProps) {
  useTitle(m.nav_resources());
  const deferredQ = useDeferredValue(q);
  // The anime and the manga, for those who may watch or read them: each
  // their own tab, and the first parts of 全部. Anyone else asking for
  // those tabs gets every resource.
  const watches = canUse(user, 'anime');
  const reads = canUse(user, 'manga');
  const anime = kind === 'anime' && watches;
  const manga = kind === 'manga' && reads;
  const category = kind === 'anime' || kind === 'manga' ? undefined : kind;
  const works = useAnimeWorks(watches);
  const found = works && findWorks(works, deferredQ, sort);
  const series = useMangaSeries(reads);
  const foundSeries = series && findSeries(series, deferredQ, sort);
  const list = $api.useQuery(
    'get',
    '/resources',
    { params: { query: { category, q: deferredQ.trim() || undefined, sort } } },
    { placeholderData: (prev) => prev, enabled: !anime && !manga },
  );
  const counts = list.data?.counts;
  const total =
    counts && (works || !watches) && (series || !reads)
      ? counts.software + counts.book + counts.music + counts.other + (works?.length ?? 0) + (series?.length ?? 0)
      : undefined;
  // 全部 starts with the anime and the manga that match, a few rows of each.
  const animeFirst = !kind && found && found.length > 0 ? found : [];
  const mangaFirst = !kind && foundSeries && foundSeries.length > 0 ? foundSeries : [];
  const media = (
    <>
      {animeFirst.length > 0 && (
        <MediaSection title={m.nav_anime()} count={animeFirst.length} onAll={() => onSearch({ category: 'anime' })}>
          <AnimeGrid works={animeFirst.slice(0, sectionShown)} />
        </MediaSection>
      )}
      {mangaFirst.length > 0 && (
        <MediaSection title={m.nav_manga()} count={mangaFirst.length} onAll={() => onSearch({ category: 'manga' })}>
          <MangaGrid series={mangaFirst.slice(0, sectionShown)} />
        </MediaSection>
      )}
    </>
  );
  const hasMedia = animeFirst.length > 0 || mangaFirst.length > 0;
  const uploads = canUpload(user);
  // What arrived since the last visit is marked; once per mount, as storage is written.
  const [since] = useState(() => newSince());
  // Books left part way in this browser, on the unfiltered list.
  const [reading] = useState(readingResources);
  const all = list.data && !kind && !deferredQ.trim() ? list.data.resources : [];
  const books = reading
    .flatMap(({ id, file, through }) =>
      all.filter((r) => r.id === id && r.category === 'book').map((r) => ({ r, file, through })),
    )
    .slice(0, readingShown);
  const resources = list.data?.resources ?? [];
  const { shown, more } = useBatches(`${kind ?? ''}|${sort}|${deferredQ.trim()}`);

  return (
    <main id="main" className="mx-auto flex max-w-[1320px] flex-col gap-5 px-5 pt-6 pb-24 sm:gap-7 md:px-10 md:pt-8">
      {/* On a phone the search goes under the title and its buttons, the full width. */}
      <div className="flex flex-wrap items-end gap-x-3 gap-y-4 sm:gap-4">
        <h1 className="flex-1 text-[28px] font-bold tracking-tight">{m.resources_title()}</h1>
        <Input
          type="search"
          aria-label={m.resources_search()}
          placeholder={m.resources_search_placeholder()}
          value={q}
          onChange={(e) => onSearch({ q: e.target.value })}
          className="h-10 rounded-full px-4 max-sm:order-last sm:w-64 sm:max-w-full"
        />
        {uploads && (
          <Link to="/resources/mine" className={buttonVariants({ variant: 'outline' })}>
            {m.mine_title()}
          </Link>
        )}
        {uploads && (
          <Link to="/resources/new" className={buttonVariants()}>
            {user.role === 'admin' ? m.new_resource_admin() : m.new_resource_friend()}
          </Link>
        )}
      </div>

      {(list.data?.myPending ?? 0) > 0 && (
        <Link
          to="/resources/mine"
          className="flex items-center gap-3 rounded-xl border border-border bg-card px-4 py-3 text-[15px] transition-colors hover:bg-accent"
        >
          <Clock size={18} className="shrink-0 text-muted-foreground" aria-hidden />
          <span className="flex-1">{m.resources_my_pending({ count: list.data?.myPending ?? 0 })}</span>
          <ChevronRight size={18} className="shrink-0 text-muted-foreground" aria-hidden />
        </Link>
      )}

      {/* The chips wrap rather than run off a phone's edge; the sort goes under them there. */}
      <div className="flex flex-col items-start gap-3 sm:flex-row">
        <Pills
          label={m.resource_category()}
          options={[
            { value: undefined, label: m.common_all(), count: total },
            ...(watches ? [{ value: 'anime' as const, label: m.nav_anime(), count: works?.length }] : []),
            ...(reads ? [{ value: 'manga' as const, label: m.nav_manga(), count: series?.length }] : []),
            ...categories.map((c) => ({ ...c, count: counts?.[c.value] })),
          ]}
          value={kind}
          onChange={(c) => onSearch({ category: c })}
          className="min-w-0 flex-1 flex-wrap"
        />
        <Select
          items={sorts.map((s) => ({ value: s.value, label: s.label() }))}
          value={sort}
          onValueChange={(v) => v && onSearch({ sort: v })}
        >
          <SelectTrigger aria-label={m.resources_sort()}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {sorts.map((s) => (
              <SelectItem key={s.value} value={s.value}>
                {s.label()}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      {books.length > 0 && <ReadingShelf books={books} />}

      {anime ? (
        found &&
        (found.length === 0 ? (
          <p className="py-16 text-center text-subtle-foreground">
            {q.trim() ? m.resources_not_found({ query: q.trim() }) : m.resources_anime_empty()}
          </p>
        ) : (
          <AnimeGrid works={found} />
        ))
      ) : manga ? (
        foundSeries &&
        (foundSeries.length === 0 ? (
          <p className="py-16 text-center text-subtle-foreground">
            {q.trim() ? m.resources_not_found({ query: q.trim() }) : m.resources_manga_empty()}
          </p>
        ) : (
          <MangaGrid series={foundSeries} />
        ))
      ) : list.isError ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-destructive">
            {m.resources_unreadable()}
          </p>
          <Button variant="outline" size="sm" disabled={list.isFetching} onClick={() => void list.refetch()}>
            {m.common_retry()}
          </Button>
        </div>
      ) : list.data && list.data.resources.length === 0 ? (
        hasMedia ? (
          media
        ) : (
          <p className="py-16 text-center text-subtle-foreground">
            {q.trim() ? m.resources_not_found({ query: q.trim() }) : m.resources_empty()}
          </p>
        )
      ) : (
        <>
          {media}
          {hasMedia && resources.length > 0 && (
            <h2 className="-mb-1 text-lg font-semibold sm:-mb-3">{m.nav_resources()}</h2>
          )}
          <ul className="grid grid-cols-1 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(260px,1fr))] sm:gap-5">
            {resources.slice(0, shown).map((r) => (
              <li key={r.id}>
                <ResourceTile
                  resource={r}
                  isNew={since !== undefined && Date.parse(r.publishedAt ?? r.updatedAt) > since}
                />
              </li>
            ))}
          </ul>
        </>
      )}
      {!anime && !manga && resources.length > shown && <MoreTrigger key={shown} onReach={more} />}
    </main>
  );
}

/** At most this many works, or series, before the resources in 全部. */
const sectionShown = 12;

type MediaSectionProps = { title: string; count: number; onAll: () => void; children: ReactNode };

/** The anime or the manga in 全部: the first few, and a way to all of them. */
function MediaSection({ title, count, onAll, children }: MediaSectionProps) {
  return (
    <section className="flex flex-col gap-3 sm:gap-4">
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="text-lg font-semibold">{title}</h2>
        {count > sectionShown && (
          <Button variant="ghost" size="sm" onClick={onAll}>
            {m.resources_section_all({ count })}
          </Button>
        )}
      </div>
      {children}
    </section>
  );
}

/** At most this many books in 繼續閱讀. */
const readingShown = 4;

/** The books left part way, each opening where reading stopped. */
function ReadingShelf({ books }: { books: { r: ResourceCard; file: number; through: number | undefined }[] }) {
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{m.resource_read_on()}</h2>
      <ul className="grid grid-cols-1 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(260px,1fr))] sm:gap-5">
        {books.map(({ r, file, through }) => (
          <li key={r.id}>
            <Link
              to="/resources/$id"
              params={{ id: r.id }}
              search={{ read: file }}
              className="flex items-center gap-3 rounded-xl border border-border bg-card p-3 shadow-card transition-colors hover:bg-accent"
            >
              <CoverThumb src={coverURL(r)} category={r.category} r18={r.r18} className="size-12 rounded-lg" />
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="line-clamp-2 font-medium">{r.title}</span>
                {through !== undefined && (
                  <span className="text-[13px] text-subtle-foreground tabular-nums">
                    {m.resource_read_through({ percent: formatPercent(through) })}
                  </span>
                )}
              </span>
              <BookOpenText size={18} aria-hidden className="shrink-0 text-subtle-foreground" />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

function ResourceTile({ resource: r, isNew }: { resource: ResourceCard; isNew: boolean }) {
  return (
    <Card
      render={<Link to="/resources/$id" params={{ id: r.id }} />}
      className="group flex h-full items-center overflow-hidden shadow-card transition hover:-translate-y-0.5 hover:shadow-lift sm:flex-col sm:items-stretch"
    >
      {/* A phone lists resources as rows, a small cover beside the name; wider screens as tiles. */}
      <Cover
        src={coverURL(r)}
        category={r.category}
        r18={r.r18}
        className="m-3 mr-0 w-24 shrink-0 rounded-md sm:m-0 sm:w-auto sm:rounded-none"
      />
      <div className="flex min-w-0 flex-col gap-1 p-3 sm:p-4">
        <span className="line-clamp-2 font-semibold">
          {isNew && <Badge className="mr-1.5 align-[2px]">{m.resources_new()}</Badge>}
          {r.title}
        </span>
        <span className="text-[13px] text-subtle-foreground">
          <Facts
            items={[
              categoryLabel(r.category),
              formatBytes(r.sizeBytes),
              m.resource_file_count({ count: r.fileCount }),
              formatWhen(r.publishedAt ?? r.updatedAt),
            ]}
          />
        </span>
        {r.matchedFile && (
          <span className="line-clamp-1 text-[13px] break-all text-muted-foreground">
            {m.resources_matched_file({ name: r.matchedFile })}
          </span>
        )}
      </div>
    </Card>
  );
}
