import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useDeferredValue, useEffect, useRef, useState } from 'react';
import { $api } from '@/api/client';
import { IconSearch } from '@/components/ui/icons';
import { Poster } from '@/features/anime/Poster';
import { categoryLabel } from '@/features/resources/categories';
import { cn } from '@/lib/cn';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

type Hit =
  | { kind: 'work'; id: number; title: string; sub: string; poster: { hasPoster: boolean; version: number } }
  | { kind: 'resource'; id: number; title: string; sub: string };

/** True while focus is in a place that takes typing, where "/" must stay a character. */
function typing(e: KeyboardEvent): boolean {
  const t = e.target as HTMLElement | null;
  return !!t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName));
}

/** Opens on Ctrl+K (⌘K) anywhere, or "/" outside a text box. */
export function useSearchHotkey(open: () => void) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') || (e.key === '/' && !typing(e))) {
        e.preventDefault();
        open();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [open]);
}

/** Search works and resources by name; arrows pick, Enter opens. */
export function SearchDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  const [q, setQ] = useState('');
  const [active, setActive] = useState(0);
  const deferred = useDeferredValue(q.trim());
  const navigate = useNavigate();

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (open && !el.open) {
      setQ('');
      setActive(0);
      el.showModal();
    }
    if (!open && el.open) el.close();
  }, [open]);

  const result = useQuery({
    ...$api.queryOptions('get', '/search', { params: { query: { q: deferred } } }),
    enabled: open && deferred !== '',
    placeholderData: keepPreviousData,
  });
  const hits: Hit[] =
    deferred === '' || !result.data
      ? []
      : [
          ...result.data.works.map((w) => ({
            kind: 'work' as const,
            id: w.id,
            title: w.title,
            sub: m.search_work_episodes({ count: w.available }),
            poster: { hasPoster: w.hasPoster, version: w.imageVersion },
          })),
          ...result.data.resources.map((r) => ({
            kind: 'resource' as const,
            id: r.id,
            title: r.title,
            sub: `${categoryLabel(r.category)} · ${formatBytes(r.sizeBytes)}`,
          })),
        ];

  const go = async (h: Hit) => {
    onClose();
    if (h.kind === 'work') await navigate({ to: '/works/$workId', params: { workId: h.id } });
    else await navigate({ to: '/resources/$id', params: { id: h.id } });
  };

  return (
    <dialog
      ref={ref}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && onClose()}
      aria-label={m.search_title()}
      className="mx-auto mt-[12vh] w-[600px] max-w-[calc(100%-24px)] overflow-hidden rounded-2xl border border-border bg-card p-0 text-foreground shadow-lift backdrop:bg-scrim/40 backdrop:backdrop-blur-sm"
    >
      <div className="flex items-center gap-3 border-b border-border-soft px-4">
        <IconSearch className="shrink-0 text-subtle-foreground" />
        <input
          type="search"
          autoFocus
          aria-label={m.search_title()}
          placeholder={m.search_placeholder()}
          value={q}
          onChange={(e) => {
            setQ(e.target.value);
            setActive(0);
          }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
              e.preventDefault();
              if (hits.length) setActive((a) => (a + (e.key === 'ArrowDown' ? 1 : hits.length - 1)) % hits.length);
            } else if (e.key === 'Enter' && hits[active]) {
              e.preventDefault();
              void go(hits[active]);
            }
          }}
          className="h-14 min-w-0 flex-1 bg-transparent text-[16px] outline-none placeholder:text-faint-foreground [&::-webkit-search-cancel-button]:hidden"
        />
        <kbd className="hidden rounded-md border border-border px-1.5 py-0.5 text-[11px] text-subtle-foreground sm:block">
          Esc
        </kbd>
      </div>
      <div className="max-h-[60vh] overflow-y-auto p-2">
        {deferred === '' ? (
          <p className="px-3 py-6 text-center text-subtle-foreground">{m.search_hint()}</p>
        ) : result.isError ? (
          <p role="alert" className="px-3 py-6 text-center text-primary">
            {m.search_failed()}
          </p>
        ) : result.data && hits.length === 0 ? (
          <p className="px-3 py-6 text-center text-subtle-foreground">{m.search_none({ query: deferred })}</p>
        ) : (
          <ul role="listbox" aria-label={m.search_title()} className="flex flex-col gap-0.5">
            {hits.map((h, i) => (
              <li key={`${h.kind}-${h.id}`} role="option" aria-selected={i === active}>
                <button
                  type="button"
                  onMouseMove={() => setActive(i)}
                  onClick={() => void go(h)}
                  className={cn(
                    'flex w-full cursor-pointer items-center gap-3 rounded-xl px-3 py-2 text-left',
                    i === active && 'bg-accent',
                  )}
                >
                  {h.kind === 'work' ? (
                    <Poster workId={h.id} title="" {...h.poster} className="w-8 shrink-0 rounded-md" />
                  ) : (
                    <span className="grid size-8 shrink-0 place-items-center rounded-md bg-muted text-[11px] text-subtle-foreground">
                      {m.search_kind_resource()}
                    </span>
                  )}
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate font-medium">{h.title}</span>
                    <span className="truncate text-[12.5px] text-subtle-foreground">{h.sub}</span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </dialog>
  );
}
