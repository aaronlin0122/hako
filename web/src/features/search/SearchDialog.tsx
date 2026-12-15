import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { Autocomplete } from '@base-ui/react/autocomplete';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { $api } from '@/api/client';
import { Search } from 'lucide-react';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Poster } from '@/features/anime/Poster';
import { Cover as MangaCover } from '@/features/manga/Cover';
import { categoryLabel } from '@/features/resources/categories';
import { CoverThumb, coverURL } from '@/features/resources/Cover';
import { formatBytes } from '@/lib/format';
import { useSettled } from '@/lib/use-settled';
import { m } from '@/paraglide/messages';
import { meQuery } from '@/api/queries';
import { recentHits, rememberHit, type Hit } from './recent';
import { stillOpen } from './still-open';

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

const onViewport = (change: () => void) => {
  window.visualViewport?.addEventListener('resize', change);
  return () => window.visualViewport?.removeEventListener('resize', change);
};

/**
 * The height left on screen: on an iPhone the keyboard covers the page
 * without making it shorter, and would hide the lower results.
 */
function useVisibleHeight(): number | undefined {
  return useSyncExternalStore(onViewport, () => window.visualViewport?.height);
}

/** Search works, manga and resources by name; arrows pick, Enter opens. A shadcn Dialog round Base UI's Autocomplete. */
export function SearchDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [q, setQ] = useState('');
  // A search per pause in typing, not per key: each can read every file name.
  const typed = q.trim();
  const settled = useSettled(typed, 200);
  const navigate = useNavigate();
  const visible = useVisibleHeight();

  const { data: user } = useQuery(meQuery);
  const [recent, setRecent] = useState<Hit[]>([]);
  useEffect(() => {
    if (open && user) setRecent(recentHits().filter((h) => stillOpen(h, user)));
  }, [open, user]);
  // Emptied as it closes: opened again, it must not search the last words
  // before it has drawn the empty field.
  const close = () => {
    setQ('');
    onClose();
  };

  const result = useQuery({
    ...$api.queryOptions('get', '/search', { params: { query: { q: settled } } }),
    enabled: open && settled !== '',
  });
  // No previous term's answer while this one waits or loads: its hits under
  // the new term would open the wrong thing on Enter.
  const found = settled === typed ? result.data : undefined;
  // By what is typed, not what has settled: the recent list must go at the
  // first key, or Enter while the search waits would open one of those.
  const hits: Hit[] =
    typed === ''
      ? recent
      : !found
        ? []
        : [
            ...found.works.map((w) => ({
              kind: 'work' as const,
              id: w.id,
              title: w.title,
              sub: m.search_work_episodes({ count: w.available }),
              poster: { hasPoster: w.hasPoster, version: w.imageVersion, r18: w.r18 },
            })),
            ...found.manga.map((s) => ({
              kind: 'manga' as const,
              id: s.id,
              title: s.title,
              sub: [m.nav_manga(), s.authors].filter(Boolean).join(m.common_title_separator()),
              cover: { hasCover: s.hasCover, version: s.imageVersion, r18: s.r18 },
            })),
            ...found.resources.map((r) => ({
              kind: 'resource' as const,
              id: r.id,
              title: r.title,
              cover: coverURL(r),
              category: r.category,
              r18: r.r18,
              // Found by a file in it: that file says why.
              sub: r.matchedFile
                ? m.resources_matched_file({ name: r.matchedFile })
                : [categoryLabel(r.category), formatBytes(r.sizeBytes)].join(m.common_title_separator()),
            })),
          ];

  const go = async (h: Hit) => {
    rememberHit(h);
    close();
    if (h.kind === 'work') await navigate({ to: '/works/$workId', params: { workId: h.id } });
    else if (h.kind === 'manga') await navigate({ to: '/manga/$mangaId', params: { mangaId: h.id } });
    else await navigate({ to: '/resources/$id', params: { id: h.id } });
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent
        showCloseButton={false}
        className="top-[12vh] max-h-[76vh] translate-y-0 gap-0 overflow-hidden p-0 sm:max-w-[600px] sm:p-0"
      >
        <DialogTitle className="sr-only">{m.search_title()}</DialogTitle>
        <Autocomplete.Root
          inline
          open
          mode="none"
          items={hits}
          value={q}
          onValueChange={setQ}
          autoHighlight
          itemToStringValue={(h) => h.title}
        >
          <div className="flex items-center gap-3 border-b border-border-soft px-4">
            <Search size={20} className="shrink-0 text-subtle-foreground" />
            <Autocomplete.Input
              autoFocus
              maxLength={100}
              aria-label={m.search_title()}
              placeholder={m.search_placeholder()}
              className="h-14 min-w-0 flex-1 bg-transparent text-[16px] outline-none placeholder:text-subtle-foreground"
            />
            <kbd className="hidden rounded-md border border-border px-1.5 py-0.5 text-[11px] text-subtle-foreground sm:block pointer-coarse:hidden">
              {m.search_close_key()}
            </kbd>
            {/* A phone has no Esc, and with the keyboard up the backdrop is hard to reach. */}
            <button
              type="button"
              onClick={close}
              className="-mr-2 min-h-tap cursor-pointer px-2 text-[15px] text-muted-foreground sm:hidden"
            >
              {m.common_cancel()}
            </button>
          </div>
          <div
            className="max-h-[60vh] overflow-y-auto p-2"
            // Below the dialog's top (12vh) and the search box (3.5rem), with a margin.
            style={visible === undefined ? undefined : { maxHeight: `min(60vh, ${visible}px - 12vh - 4.5rem)` }}
          >
            {typed === '' ? (
              recent.length > 0 ? (
                <p className="px-3 pt-1 pb-1.5 text-[12px] font-medium text-subtle-foreground">{m.search_recent()}</p>
              ) : (
                <p className="px-3 py-6 text-center text-subtle-foreground">{m.search_hint()}</p>
              )
            ) : result.isError ? (
              <p role="alert" className="px-3 py-6 text-center text-destructive">
                {m.search_failed()}
              </p>
            ) : !found ? (
              <p className="px-3 py-6 text-center text-subtle-foreground">{m.common_loading()}</p>
            ) : hits.length === 0 ? (
              <p className="px-3 py-6 text-center text-subtle-foreground">{m.search_none({ query: typed })}</p>
            ) : null}
            <Autocomplete.List aria-label={m.search_title()} className="flex flex-col gap-0.5 empty:hidden">
              {(h: Hit) => (
                <Autocomplete.Item
                  key={`${h.kind}-${h.id}`}
                  value={h}
                  onClick={() => void go(h)}
                  className="flex w-full cursor-pointer items-center gap-3 rounded-xl px-3 py-2 text-left outline-none data-highlighted:bg-accent"
                >
                  {h.kind === 'work' ? (
                    <Poster
                      workId={h.id}
                      title=""
                      {...h.poster}
                      r18={h.poster.r18 ?? false}
                      className="w-8 shrink-0 rounded-md"
                    />
                  ) : h.kind === 'manga' ? (
                    <MangaCover
                      series={{
                        id: h.id,
                        title: '',
                        hasCover: h.cover.hasCover,
                        imageVersion: h.cover.version,
                        r18: h.cover.r18,
                      }}
                      className="w-8 shrink-0 rounded-md"
                    />
                  ) : (
                    <>
                      <CoverThumb src={h.cover} category={h.category ?? 'other'} r18={h.r18 ?? false} />
                      <span className="sr-only">{m.search_kind_resource()}</span>
                    </>
                  )}
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate font-medium">{h.title}</span>
                    <span className="truncate text-[12.5px] text-subtle-foreground">{h.sub}</span>
                  </span>
                </Autocomplete.Item>
              )}
            </Autocomplete.List>
          </div>
        </Autocomplete.Root>
      </DialogContent>
    </Dialog>
  );
}
