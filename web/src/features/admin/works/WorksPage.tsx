import { useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, type AdminWork } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Poster } from '@/features/anime/Poster';
import { formatBytes, formatDate, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { WorkDialog } from './WorkDialog';

/** Every work in the library, to rename, refresh, re-read or remove. */
export function WorksPage() {
  const { data: works } = useSuspenseQuery($api.queryOptions('get', '/admin/anime/works'));
  const [filter, setFilter] = useState('');
  const [open, setOpen] = useState<AdminWork>();
  const needle = filter.trim().toLowerCase();
  const shown = needle
    ? works.filter((w) => `${w.title} ${w.originalTitle} ${w.folder}`.toLowerCase().includes(needle))
    : works;

  return (
    <div className="flex max-w-[880px] flex-col gap-5">
      <div className="flex flex-wrap items-center gap-4">
        <h2 className="text-xl font-semibold">
          {m.works_title()}
          <span className="ml-2 text-base font-normal text-fg-subtle tabular-nums">{works.length}</span>
        </h2>
        <span className="flex-1" />
        {works.length > 0 && (
          <input
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={m.works_filter()}
            aria-label={m.works_filter()}
            className="h-10 w-56 rounded-lg border border-line bg-bg px-3 outline-none focus:border-fg-muted"
          />
        )}
        <Link
          to="/admin/anime/import"
          className="inline-flex h-10 items-center rounded-lg bg-primary px-4 font-medium text-on-primary hover:opacity-90"
        >
          {m.admin_import_anime()}
        </Link>
      </div>

      {works.length === 0 ? (
        <p className="text-fg-subtle">{m.works_none()}</p>
      ) : shown.length === 0 ? (
        <p className="text-fg-subtle">{m.works_no_match()}</p>
      ) : (
        <ul className="flex flex-col">
          {shown.map((w) => (
            <WorkRow key={w.id} work={w} onManage={() => setOpen(w)} />
          ))}
        </ul>
      )}
      {open && <WorkDialog work={open} onClose={() => setOpen(undefined)} />}
    </div>
  );
}

function WorkRow({ work: w, onManage }: { work: AdminWork; onManage: () => void }) {
  const facts = [
    m.works_episodes({ have: w.episodes, total: w.total || w.episodes }),
    formatBytes(w.sizeBytes),
    m.works_added({ date: formatDate(w.createdAt) }),
    w.lastWatchedAt ? m.works_last_watched({ when: formatWhen(w.lastWatchedAt) }) : m.works_never_watched(),
  ];
  return (
    <li className="flex items-center gap-4 border-b border-line-soft py-3">
      <Poster workId={w.id} title="" hasPoster={w.hasPoster} version={w.imageVersion} className="w-11 shrink-0" />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <Link
          to="/works/$workId"
          params={{ workId: w.id }}
          className="truncate font-medium hover:underline hover:underline-offset-4"
        >
          {w.title}
        </Link>
        <span className="truncate text-[13px] text-fg-subtle">{facts.join(' · ')}</span>
        {(w.missing > 0 || w.unreadable > 0) && (
          <span className="text-[13px] text-accent">
            {[
              w.missing > 0 ? m.works_missing({ count: w.missing }) : '',
              w.unreadable > 0 ? m.works_unreadable({ count: w.unreadable }) : '',
            ]
              .filter(Boolean)
              .join(' · ')}
          </span>
        )}
      </div>
      <Button size="sm" variant="outline" onClick={onManage}>
        {m.works_manage()}
      </Button>
    </li>
  );
}
