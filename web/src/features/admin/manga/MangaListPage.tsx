import { keepPreviousData, useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useDeferredValue, useState } from 'react';
import { $api, type AdminManga } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Cover } from '@/features/manga/Cover';
import { formatBytes, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { MangaDialog } from './MangaDialog';
import { pageTitle } from '@/components/ui/headings';

type MangaListPageProps = {
  /** A series whose dialog starts open. */
  manage?: number;
  /** Called when that dialog closes. */
  onManaged: () => void;
};

/** Every manga series in the library, to edit, refresh, renumber or remove. */
export function MangaListPage({ manage, onManaged }: MangaListPageProps) {
  const { data: list } = useSuspenseQuery($api.queryOptions('get', '/admin/manga'));
  const [filter, setFilter] = useState('');
  // The id, not the row: the dialog shows the row as it is after each change.
  const [openId, setOpenId] = useState(manage);
  const open = list.find((s) => s.id === openId);
  const needle = useDeferredValue(filter.trim());
  const matching = useQuery({
    ...$api.queryOptions('get', '/admin/manga/matching', { params: { query: { q: needle } } }),
    enabled: needle !== '',
    placeholderData: keepPreviousData,
  });
  const found = needle && matching.data ? new Set(matching.data.ids) : undefined;
  const shown = found ? list.filter((s) => found.has(s.id)) : list;

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-4">
        <h1 className={pageTitle}>
          {m.manga_manage_title()}
          <span className="ml-2 text-base font-normal text-subtle-foreground tabular-nums">{list.length}</span>
        </h1>
        <span className="flex-1" />
        {list.length > 0 && (
          <Input
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={m.works_filter()}
            aria-label={m.works_filter()}
            className="h-10 w-56"
          />
        )}
        <Link to="/admin/manga/import" className={buttonVariants()}>
          {m.manga_import_title()}
        </Link>
      </div>
      {list.length === 0 ? (
        <p className="text-subtle-foreground">{m.manga_manage_none()}</p>
      ) : shown.length === 0 ? (
        <p className="text-subtle-foreground">{m.works_no_match()}</p>
      ) : (
        <Card render={<ul />} variant="list">
          {shown.map((s) => (
            <SeriesRow key={s.id} series={s} onManage={() => setOpenId(s.id)} />
          ))}
        </Card>
      )}
      {open && (
        <MangaDialog
          series={open}
          onClose={() => {
            if (open.id === manage) onManaged();
            setOpenId(undefined);
          }}
        />
      )}
    </div>
  );
}

function SeriesRow({ series: s, onManage }: { series: AdminManga; onManage: () => void }) {
  const facts = [
    m.manga_volume_count({ count: s.volumes }),
    s.sizeBytes > 0 ? formatBytes(s.sizeBytes) : '',
    s.bangumiId === 0 ? m.manga_import_no_book() : '',
    m.manga_manage_updated({ when: formatWhen(s.updatedAt) }),
  ];
  return (
    <li className="flex items-center gap-4 px-4 py-3">
      <Cover series={{ ...s, title: '' }} className="w-11 shrink-0" />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <Link
          to="/manga/$mangaId"
          params={{ mangaId: s.id }}
          className="truncate font-medium hover:underline hover:underline-offset-4 pointer-coarse:-my-2 pointer-coarse:py-2"
        >
          {s.title}
        </Link>
        <span className="truncate text-[13px] text-subtle-foreground">
          {facts.filter(Boolean).join(m.common_title_separator())}
        </span>
        {(s.pending > 0 || s.failed > 0) && (
          <span className="text-[13px] text-muted-foreground">
            {[
              s.pending > 0 ? m.manga_manage_pending({ count: s.pending }) : '',
              s.failed > 0 ? m.manga_manage_failed({ count: s.failed }) : '',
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
