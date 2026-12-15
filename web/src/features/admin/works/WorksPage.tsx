import { buttonVariants } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Input } from '@/components/ui/input';
import { Card } from '@/components/ui/card';
import { keepPreviousData, useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useDeferredValue, useState } from 'react';
import { $api, type AdminWork } from '@/api/client';
import { adminWorksQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Pills } from '@/components/ui/pills';
import { Poster } from '@/features/anime/Poster';
import { formatBytes, formatDate, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { getLocale } from '@/paraglide/runtime';
import { WorkDialog } from './WorkDialog';
import { pageTitle } from '@/components/ui/headings';

type WorkSort = 'added' | 'title' | 'size' | 'watched';

const sorts: { value: WorkSort; label: () => string }[] = [
  { value: 'added', label: m.works_sort_added },
  { value: 'title', label: m.works_sort_title },
  { value: 'size', label: m.works_sort_size },
  { value: 'watched', label: m.works_sort_watched },
];

const byTitle = new Intl.Collator(getLocale());

/** Orders works newest first, by name, largest first or last watched first. */
function compare(sort: WorkSort): (a: AdminWork, b: AdminWork) => number {
  switch (sort) {
    case 'title':
      return (a, b) => byTitle.compare(a.title, b.title);
    case 'size':
      return (a, b) => b.sizeBytes - a.sizeBytes;
    case 'watched':
      // Never watched goes last.
      return (a, b) => (b.lastWatchedAt ?? '').localeCompare(a.lastWatchedAt ?? '');
    case 'added':
      return (a, b) => b.createdAt.localeCompare(a.createdAt);
  }
}

type WorksPageProps = {
  /** A work whose dialog starts open. */
  manage?: number;
  /** Called when that dialog closes. */
  onManaged: () => void;
};

/** Every work in the library, to rename, refresh, re-read or remove. */
export function WorksPage({ manage, onManaged }: WorksPageProps) {
  const { data: works } = useSuspenseQuery(adminWorksQuery);
  const [filter, setFilter] = useState('');
  const [sort, setSort] = useState<WorkSort>('added');
  const [onlyTrouble, setOnlyTrouble] = useState(false);
  // The id, not the row: the dialog shows the row as it is after each change.
  const [openId, setOpenId] = useState(manage);
  const open = works.find((w) => w.id === openId);
  const trouble = works.filter(inTrouble);
  // The server compares, so 「學生會」 finds 「学生会」; until it answers, the last answer holds.
  const needle = useDeferredValue(filter.trim());
  const matching = useQuery({
    ...$api.queryOptions('get', '/admin/anime/works/matching', { params: { query: { q: needle } } }),
    enabled: needle !== '',
    placeholderData: keepPreviousData,
  });
  const found = needle && matching.data ? new Set(matching.data.ids) : undefined;
  // Once the last problem is fixed the pills go: so does the filter.
  const showTrouble = onlyTrouble && trouble.length > 0;
  const shown = (showTrouble ? trouble : works).filter((w) => !found || found.has(w.id)).toSorted(compare(sort));

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-4">
        <h1 className={pageTitle}>
          {m.works_title()}
          <span className="ml-2 text-base font-normal text-subtle-foreground tabular-nums">{works.length}</span>
        </h1>
        <span className="flex-1" />
        {works.length > 0 && (
          <Input
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={m.works_filter()}
            aria-label={m.works_filter()}
            className="h-10 w-56"
          />
        )}
        <Link to="/admin/anime/import" className={buttonVariants()}>
          {m.admin_import_anime()}
        </Link>
      </div>

      {works.length > 1 && (
        <div className="flex flex-wrap items-center gap-3">
          {trouble.length > 0 && (
            <Pills
              label={m.works_show()}
              options={[
                { value: 'all', label: m.common_all(), count: works.length },
                { value: 'trouble', label: m.works_show_trouble(), count: trouble.length },
              ]}
              value={showTrouble ? 'trouble' : 'all'}
              onChange={(v) => setOnlyTrouble(v === 'trouble')}
            />
          )}
          <span className="flex-1" />
          <Select
            items={sorts.map((s) => ({ value: s.value, label: s.label() }))}
            value={sort}
            onValueChange={(v) => v && setSort(v)}
          >
            <SelectTrigger aria-label={m.works_sort()}>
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
      )}
      {works.length === 0 ? (
        <p className="text-subtle-foreground">{m.works_none()}</p>
      ) : shown.length === 0 ? (
        <p className="text-subtle-foreground">{m.works_no_match()}</p>
      ) : (
        <Card render={<ul />} variant="list">
          {shown.map((w) => (
            <WorkRow key={w.id} work={w} onManage={() => setOpenId(w.id)} />
          ))}
        </Card>
      )}
      {open && (
        <WorkDialog
          work={open}
          onClose={() => {
            if (open.id === manage) onManaged();
            setOpenId(undefined);
          }}
        />
      )}
    </div>
  );
}

/** A work with an episode whose file is gone or cannot be read. */
function inTrouble(w: AdminWork): boolean {
  return w.missing > 0 || w.unreadable > 0;
}

function WorkRow({ work: w, onManage }: { work: AdminWork; onManage: () => void }) {
  const total = w.total || w.episodes;
  const facts = [
    total > 0 ? m.works_episodes({ have: w.episodes, total }) : m.works_no_episodes(),
    w.sizeBytes > 0 ? formatBytes(w.sizeBytes) : '',
    m.works_added({ date: formatDate(w.createdAt) }),
    w.lastWatchedAt ? m.works_last_watched({ when: formatWhen(w.lastWatchedAt) }) : m.works_never_watched(),
  ];
  return (
    <li className="flex items-center gap-4 px-4 py-3">
      <Poster
        workId={w.id}
        title=""
        hasPoster={w.hasPoster}
        version={w.imageVersion}
        r18={w.r18}
        className="w-11 shrink-0"
      />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <Link
          to="/works/$workId"
          params={{ workId: w.id }}
          className="truncate font-medium hover:underline hover:underline-offset-4 pointer-coarse:-my-2 pointer-coarse:py-2"
        >
          {w.title}
        </Link>
        <span className="truncate text-[13px] text-subtle-foreground">
          {facts.filter(Boolean).join(m.common_title_separator())}
        </span>
        {inTrouble(w) && (
          <span className="text-[13px] text-destructive">
            {[
              w.missing > 0 ? m.works_missing({ count: w.missing }) : '',
              w.unreadable > 0 ? m.works_unreadable({ count: w.unreadable }) : '',
            ]
              .filter(Boolean)
              .join(m.common_title_separator())}
          </span>
        )}
      </div>
      <Button size="sm" variant="outline" onClick={onManage}>
        {m.works_manage()}
      </Button>
    </li>
  );
}
