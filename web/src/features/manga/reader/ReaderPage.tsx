import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, type ToOptions } from '@tanstack/react-router';
import { ArrowLeft, ChevronLeft, ChevronRight, Download, Settings2 } from 'lucide-react';
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { $api, api, type MangaReader } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { useTitle } from '@/components/ui/use-title';
import { useLeave } from '@/lib/leave';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { volumeLabel } from '../volume';
import {
  keyStep,
  loadSettings,
  saveSettings,
  spreadOf,
  spreads,
  tapStep,
  type Direction,
  type Layout,
  type Settings,
} from './layout';

/** Wide enough, and wider than tall, for two pages side by side. */
const wideQuery = '(min-width: 900px) and (min-aspect-ratio: 1/1)';

function useWide(): boolean {
  return useSyncExternalStore(
    (onChange) => {
      const q = matchMedia(wideQuery);
      q.addEventListener('change', onChange);
      return () => q.removeEventListener('change', onChange);
    },
    () => matchMedia(wideQuery).matches,
  );
}

/**
 * Saves the last page seen a moment after it changes, and on leaving the
 * volume, the site or the screen: an iPhone's home-screen app put away is
 * often only hidden, its timers stopped.
 */
function useSaveProgress(volumeId: number) {
  const queryClient = useQueryClient();
  // The place first seen is where the volume opened, as it was left:
  // opening it saves nothing, so a look at an earlier volume does not
  // become the place to go on from, nor a page past a shortened volume's
  // end mark it read.
  const latest = useRef<{ page: number; finished: boolean }>(undefined);
  const saved = useRef<{ page: number; finished: boolean }>(undefined);
  const timer = useRef<number>(undefined);
  const save = useCallback(
    async (keepalive = false) => {
      const p = latest.current;
      if (!p || !saved.current || (p.page === saved.current.page && p.finished === saved.current.finished)) return;
      const before = saved.current;
      saved.current = p;
      const { error } = await api
        .PUT('/manga/volumes/{id}/progress', { params: { path: { id: volumeId } }, body: p, keepalive })
        .catch((error: unknown) => ({ error }));
      // Not saved: the next change, or leaving, tries again.
      if (error !== undefined && saved.current === p) saved.current = before;
    },
    [volumeId],
  );
  useEffect(() => {
    const onHide = () => void save(true);
    const onHidden = () => {
      if (document.visibilityState === 'hidden') onHide();
    };
    window.addEventListener('pagehide', onHide);
    document.addEventListener('visibilitychange', onHidden);
    return () => {
      window.removeEventListener('pagehide', onHide);
      document.removeEventListener('visibilitychange', onHidden);
      window.clearTimeout(timer.current);
      // The series and shelf show the place once it is saved.
      void save(true).finally(() => invalidatePaths(queryClient, '/manga'));
    };
  }, [save, queryClient]);
  return useCallback(
    (page: number, finished: boolean) => {
      latest.current = { page, finished };
      if (!saved.current) {
        saved.current = latest.current;
        return;
      }
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => void save(), 1000);
    },
    [save],
  );
}

/**
 * The page a volume opens at: where it was left, or its start once read to
 * the end; a volume read again part way opens where that stopped.
 */
function opensAt(v: { page: number; finished: boolean; pages: unknown[] }): number {
  const last = Math.max(0, v.pages.length - 1);
  return v.finished && v.page >= last ? 0 : Math.min(v.page, last);
}

/** A volume a member reads, keeping their place. */
export function ReaderPage({ volumeId }: { volumeId: number }) {
  const { data: v } = $api.useSuspenseQuery('get', '/manga/volumes/{id}', { params: { path: { id: volumeId } } });
  const onSeen = useSaveProgress(v.id);
  const source = useMemo<ReaderSource>(
    () => ({
      page: (i) => `/api/manga/volumes/${v.id}/pages/${i}?v=${v.pageVersion}`,
      download: `/api/manga/volumes/${v.id}/download`,
      back: { to: '/manga/$mangaId', params: { mangaId: v.mangaId } },
      volume: (id) => ({ to: '/read/$volumeId', params: { volumeId: id } }),
      onSeen,
    }),
    [v, onSeen],
  );
  return <Reader reader={v} source={source} />;
}

/** Where a volume's pages come from, and where the reader leads. */
export type ReaderSource = {
  page: (i: number) => string;
  /** Saves the volume, when the reader may. */
  download: string;
  /** The series. */
  back: ToOptions;
  /** Another volume of the series. */
  volume: (id: number) => ToOptions;
  /** Told the last page seen, and whether the end was reached. */
  onSeen?: (page: number, ended: boolean) => void;
};

/** A volume full screen: a page or two at a time, turned by key, tap or swipe, or one long column. */
export function Reader({ reader: v, source }: { reader: MangaReader; source: ReaderSource }) {
  useTitle(volumeLabel(v), v.title);
  const navigate = useNavigate();
  const [settings, setSettings] = useState(loadSettings);
  const change = (s: Partial<Settings>) => {
    const next = { ...settings, ...s };
    setSettings(next);
    saveSettings(next);
  };
  const wide = useWide();
  const layout: Layout = settings.layout === 'auto' ? (wide ? 'double' : 'single') : settings.layout;
  const groups = useMemo(() => spreads(v.pages, layout), [v.pages, layout]);
  const last = v.pages.length - 1;
  // Where the reader is, by page. Past the last page is the end, which
  // offers the next volume.
  const [page, setPage] = useState(() => opensAt(v));
  const [ended, setEnded] = useState(false);
  const [bars, setBars] = useState(true);
  // A mouse near the top or bottom edge shows the bars while it stays there.
  const [peek, setPeek] = useState(false);
  const [panel, setPanel] = useState(false);
  const at = spreadOf(groups, page);
  const shown = groups[at] ?? [];
  const seen = Math.max(page, ...shown);

  const { onSeen } = source;
  useEffect(() => onSeen?.(seen, ended), [onSeen, seen, ended]);

  const src = source.page;
  const { leave, onClick: onLeave } = useLeave(source.back);
  const openVolume = useCallback(
    (id: number) => void navigate({ ...source.volume(id), replace: true }),
    [navigate, source],
  );

  const turn = (step: -1 | 0 | 1) => {
    if (step === 0) return;
    setBars(false);
    setPanel(false);
    if (step > 0) {
      if (ended) {
        if (v.next) openVolume(v.next.id);
      } else if (at >= groups.length - 1) setEnded(true);
      else setPage(groups[at + 1]![0]!);
    } else if (ended) setEnded(false);
    else if (at > 0) setPage(groups[at - 1]![0]!);
  };
  const turnRef = useRef(turn);
  turnRef.current = turn;

  // The column scrolls itself; paged, the keys turn the page.
  const scroller = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey || e.ctrlKey || e.metaKey) return;
      if (e.key === 'Escape') {
        // The settings first, then the reader.
        if (panel) setPanel(false);
        else leave();
        return;
      }
      // Tab reaches the bars, which a page turn hid.
      if (e.key === 'Tab') {
        setBars(true);
        return;
      }
      if (e.shiftKey) return;
      // The slider takes the arrows; a button takes Space and Enter.
      if (e.target instanceof HTMLInputElement) return;
      if (e.target instanceof HTMLButtonElement && (e.key === ' ' || e.key === 'Enter')) return;
      if (layout === 'scroll') return;
      const step = keyStep(e.key, settings.direction);
      if (step === 0) return;
      e.preventDefault();
      turnRef.current(step);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  // The column takes the keys (PageDown, Space, arrows) without a click first.
  useEffect(() => {
    if (layout === 'scroll') scroller.current?.focus({ preventScroll: true });
  }, [layout]);

  // The next pages load while this one is read.
  useEffect(() => {
    if (layout === 'scroll') return;
    for (const g of groups.slice(at + 1, at + 3)) for (const i of g) new Image().src = src(i);
  }, [groups, at, layout, src]);

  // In the column, the page is the one across the middle of the screen,
  // and the end is reached at the bottom. Where in it the middle is, kept
  // with the column's width, holds the place when the width changes.
  const anchor = useRef<{ page: number; at: number; width: number }>(undefined);
  const measure = () => {
    const el = scroller.current;
    if (!el) return;
    // The pages are resizing: the place is put back by the observer below.
    if (anchor.current && anchor.current.width !== el.clientWidth) return;
    const middle = el.scrollTop + el.clientHeight / 2;
    let current: HTMLImageElement | undefined;
    for (const img of el.querySelectorAll<HTMLImageElement>('img[data-page]')) {
      if (img.offsetTop > middle) break;
      current = img;
    }
    const at = current ? (middle - current.offsetTop) / Math.max(current.offsetHeight, 1) : 0;
    anchor.current = { page: Number(current?.dataset.page ?? 0), at, width: el.clientWidth };
    setPage(anchor.current.page);
    setEnded(el.scrollTop + el.clientHeight >= el.scrollHeight - 4);
  };
  // Turned sideways, the pages grow taller while the scroll stays put,
  // which would land pages earlier: keep the middle where it was.
  useEffect(() => {
    const el = scroller.current;
    if (layout !== 'scroll' || !el) return;
    const ro = new ResizeObserver(() => {
      const a = anchor.current;
      if (!a || a.width === el.clientWidth) return;
      const img = el.querySelector<HTMLImageElement>(`img[data-page="${a.page}"]`);
      anchor.current = { ...a, width: el.clientWidth };
      if (img) el.scrollTop = img.offsetTop + a.at * img.offsetHeight - el.clientHeight / 2;
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [layout]);
  // Changing to the column keeps the page in view.
  const placed = useRef(false);
  useLayoutEffect(() => {
    if (layout !== 'scroll') {
      placed.current = false;
      // Where the column was is not where it opens again.
      anchor.current = undefined;
      return;
    }
    if (placed.current) return;
    placed.current = true;
    const img = scroller.current?.querySelector<HTMLImageElement>(`img[data-page="${page}"]`);
    if (img && scroller.current) scroller.current.scrollTop = img.offsetTop;
  }, [layout, page]);

  const jump = (to: number) => {
    setEnded(false);
    setPage(to);
    if (layout === 'scroll') {
      const img = scroller.current?.querySelector<HTMLImageElement>(`img[data-page="${to}"]`);
      if (img && scroller.current) scroller.current.scrollTop = img.offsetTop;
    }
  };

  const end = (
    <EndCard
      reader={v}
      back={source.back}
      onLeave={onLeave}
      onNext={v.next ? () => openVolume(v.next!.id) : undefined}
    />
  );

  return (
    <main
      id="main"
      className="fixed inset-0 z-40 bg-player-bg text-player-fg select-none"
      onPointerMove={(e) => {
        if (e.pointerType !== 'mouse') return;
        setPeek(e.clientY < EDGE || e.clientY > window.innerHeight - EDGE);
      }}
      onPointerLeave={() => setPeek(false)}
    >
      {layout === 'scroll' ? (
        <div
          ref={scroller}
          onScroll={measure}
          onClick={() => {
            setBars((b) => !b);
            setPanel(false);
          }}
          tabIndex={-1}
          className="size-full overflow-y-auto overscroll-contain outline-none"
        >
          <div className="mx-auto flex max-w-[960px] flex-col">
            {v.pages.map((p, i) => (
              <img
                key={i}
                data-page={i}
                src={src(i)}
                alt={m.manga_page_alt({ page: i + 1 })}
                width={p.w}
                height={p.h}
                loading="lazy"
                draggable={false}
                className="h-auto w-full"
              />
            ))}
            <div className="py-16">{end}</div>
          </div>
        </div>
      ) : (
        <Pages
          shown={shown}
          direction={settings.direction}
          src={src}
          first={at === 0 && !ended}
          onTurn={turn}
          onBars={() => {
            setBars((b) => !b);
            setPanel(false);
          }}
        >
          {ended && <div className="absolute inset-0 grid place-items-center bg-player-bg">{end}</div>}
        </Pages>
      )}

      {(bars || peek) && (
        <>
          <div className="absolute inset-x-0 top-0 flex items-center gap-2 bg-player-bg/85 pt-[max(env(safe-area-inset-top),0.5rem)] pb-2 backdrop-blur pr-[max(env(safe-area-inset-right),0.75rem)] pl-[max(env(safe-area-inset-left),0.75rem)] md:pr-[max(env(safe-area-inset-right),1.25rem)] md:pl-[max(env(safe-area-inset-left),1.25rem)]">
            <Link
              {...source.back}
              onClick={onLeave}
              aria-label={m.manga_reader_back()}
              title={m.manga_reader_back()}
              className={barButton}
            >
              <ArrowLeft size={20} />
            </Link>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate font-semibold">{v.title}</span>
              <span className="truncate text-[13px] text-player-muted">{volumeLabel(v)}</span>
            </span>
            {v.canDownload && (
              <a
                href={source.download}
                download
                aria-label={m.manga_download_volume()}
                title={m.manga_download_volume()}
                className={barButton}
              >
                <Download size={20} />
              </a>
            )}
            <button
              type="button"
              aria-label={m.manga_reader_settings()}
              title={m.manga_reader_settings()}
              aria-expanded={panel}
              onClick={() => {
                // Opened from bars the mouse showed, they stay while it is used.
                setBars(true);
                setPanel((p) => !p);
              }}
              className={cn(barButton, panel && 'bg-on-scrim/15')}
            >
              <Settings2 size={20} />
            </button>
          </div>

          <div className="absolute inset-x-0 bottom-0 flex flex-col">
            {panel && (
              <div className="px-3 pb-3">
                <SettingsPanel settings={settings} onChange={change} />
              </div>
            )}
            <div className="bg-player-bg/85 pt-2 pb-[max(env(safe-area-inset-bottom),0.5rem)] backdrop-blur pr-[max(env(safe-area-inset-right),0.75rem)] pl-[max(env(safe-area-inset-left),0.75rem)] md:pr-[max(env(safe-area-inset-right),1.25rem)] md:pl-[max(env(safe-area-inset-left),1.25rem)]">
              <div className={cn('flex items-center gap-2', settings.direction === 'rtl' && 'flex-row-reverse')}>
                <VolumeButton to={v.prev} label={m.manga_reader_prev_volume()} onOpen={openVolume}>
                  {settings.direction === 'rtl' ? <ChevronRight size={20} /> : <ChevronLeft size={20} />}
                </VolumeButton>
                <input
                  type="range"
                  min={0}
                  max={last}
                  value={seen}
                  dir={settings.direction}
                  aria-label={m.manga_reader_page()}
                  aria-valuetext={m.manga_reader_position({ page: seen + 1, pages: v.pages.length })}
                  onChange={(e) => jump(Number(e.currentTarget.value))}
                  className="h-8 min-w-0 flex-1 cursor-pointer accent-player-accent"
                />
                <span className="w-[76px] shrink-0 text-center text-[13px] text-player-muted tabular-nums">
                  {m.manga_reader_position({ page: seen + 1, pages: v.pages.length })}
                </span>
                <VolumeButton to={v.next} label={m.manga_reader_next_volume()} onOpen={openVolume}>
                  {settings.direction === 'rtl' ? <ChevronLeft size={20} /> : <ChevronRight size={20} />}
                </VolumeButton>
              </div>
            </div>
          </div>
        </>
      )}
    </main>
  );
}

/** Whether the page is pinched larger than the screen. */
function useZoomed(): boolean {
  return useSyncExternalStore(
    (onChange) => {
      window.visualViewport?.addEventListener('resize', onChange);
      return () => window.visualViewport?.removeEventListener('resize', onChange);
    },
    () => (window.visualViewport?.scale ?? 1) > 1.01,
  );
}

/** How near the top or bottom edge, in pixels, a mouse shows the bars: a little more than they are tall. */
const EDGE = 80;

const barButton =
  'grid size-10 pointer-coarse:size-tap shrink-0 cursor-pointer place-items-center rounded-full text-player-fg transition hover:bg-on-scrim/10 disabled:cursor-default disabled:opacity-30 disabled:hover:bg-transparent';

type PagesProps = {
  /** The pages shown together, in reading order. */
  shown: number[];
  direction: Direction;
  src: (page: number) => string;
  /** The cover is shown: with nothing before it, a tap anywhere turns forward. */
  first: boolean;
  onTurn: (step: -1 | 0 | 1) => void;
  onBars: () => void;
  children: ReactNode;
};

/**
 * A page or two, as large as the screen allows. A tap on the outer thirds
 * turns the page and one in the middle shows the bars, except on the cover,
 * where any tap opens the book; on a phone a swipe
 * turns it too, unless the page is pinched larger.
 */
function Pages({ shown, direction, src, first, onTurn, onBars, children }: PagesProps) {
  // Read right to left, the first of two pages is on the right.
  const ordered = direction === 'rtl' ? [...shown].reverse() : shown;
  const down = useRef<{ id: number; x: number; y: number }>(undefined);
  const zoomed = useZoomed();
  return (
    <div
      // Swipes turn pages, so the browser only zooms; zoomed in, one finger
      // moves around the page instead.
      className={cn('relative size-full', zoomed ? 'touch-auto' : 'touch-pinch-zoom')}
      onPointerDown={(e) => {
        if (e.pointerType === 'mouse' && e.button !== 0) return;
        down.current = e.isPrimary ? { id: e.pointerId, x: e.clientX, y: e.clientY } : undefined;
      }}
      onPointerCancel={() => (down.current = undefined)}
      onPointerUp={(e) => {
        const from = down.current;
        down.current = undefined;
        if (!from || from.id !== e.pointerId) return;
        if ((window.visualViewport?.scale ?? 1) > 1.01) return;
        const dx = e.clientX - from.x;
        const dy = e.clientY - from.y;
        if (Math.abs(dx) > 50 && Math.abs(dx) > 1.5 * Math.abs(dy)) {
          // A page is pulled the way it turns: right to left, from left to right.
          onTurn(dx > 0 === (direction === 'rtl') ? 1 : -1);
          return;
        }
        if (Math.hypot(dx, dy) > 10) return;
        const step = tapStep(e.clientX / window.innerWidth, direction);
        if (step === 0) onBars();
        // On the cover either side opens the book: there is nothing before it.
        else onTurn(first ? 1 : step);
      }}
    >
      <div className="flex size-full items-center justify-center">
        {ordered.map((i, k) => (
          <img
            key={i}
            src={src(i)}
            alt={m.manga_page_alt({ page: i + 1 })}
            draggable={false}
            className={cn(
              'h-full min-w-0 object-contain',
              ordered.length === 2 ? (k === 0 ? 'w-1/2 object-right' : 'w-1/2 object-left') : 'w-full',
            )}
          />
        ))}
      </div>
      {children}
    </div>
  );
}

type VolumeButtonProps = {
  to: MangaReader['next'];
  label: string;
  onOpen: (id: number) => void;
  children: ReactNode;
};

function VolumeButton({ to, label, onOpen, children }: VolumeButtonProps) {
  const name = to ? `${label}${m.common_title_separator()}${volumeLabel(to)}` : label;
  return (
    <button
      type="button"
      disabled={!to}
      aria-label={name}
      title={name}
      onClick={() => to && onOpen(to.id)}
      className={barButton}
    >
      {children}
    </button>
  );
}

/** Which way pages turn, and how many show at once. */
function SettingsPanel({ settings, onChange }: { settings: Settings; onChange: (s: Partial<Settings>) => void }) {
  return (
    <div className="mx-auto flex w-full max-w-[520px] flex-col gap-3 rounded-xl bg-player-panel/95 p-4 text-[14px] shadow-lg backdrop-blur">
      <Choice
        label={m.manga_reader_direction()}
        value={settings.direction}
        options={[
          { value: 'ltr', label: m.manga_reader_ltr() },
          { value: 'rtl', label: m.manga_reader_rtl() },
        ]}
        onChange={(direction) => onChange({ direction })}
      />
      <Choice
        label={m.manga_reader_layout()}
        value={settings.layout}
        options={[
          { value: 'auto', label: m.manga_reader_auto() },
          { value: 'single', label: m.manga_reader_single() },
          { value: 'double', label: m.manga_reader_double() },
          { value: 'scroll', label: m.manga_reader_scroll() },
        ]}
        onChange={(layout) => onChange({ layout })}
      />
    </div>
  );
}

type ChoiceProps<T extends string> = {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onChange: (value: T) => void;
};

function Choice<T extends string>({ label, value, options, onChange }: ChoiceProps<T>) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap items-center gap-x-3 gap-y-2">
      <span className="w-16 shrink-0 text-player-muted">{label}</span>
      <span className="flex flex-wrap gap-1.5">
        {options.map((o) => (
          <button
            key={o.value}
            type="button"
            aria-pressed={o.value === value}
            onClick={() => onChange(o.value)}
            className={cn(
              'cursor-pointer rounded-full px-3.5 py-1.5 transition',
              o.value === value ? 'bg-player-accent font-semibold text-player-bg' : 'hover:bg-on-scrim/10',
            )}
          >
            {o.label}
          </button>
        ))}
      </span>
    </div>
  );
}

/** The end of a volume: on to the next, or back to the series. */
type EndCardProps = {
  reader: MangaReader;
  back: ToOptions;
  onLeave: (e: MouseEvent) => void;
  onNext: (() => void) | undefined;
};

function EndCard({ reader: v, back, onLeave, onNext }: EndCardProps) {
  return (
    <div
      className="mx-auto flex max-w-[360px] flex-col items-center gap-4 px-6 text-center"
      onPointerUp={(e) => e.stopPropagation()}
      onClick={(e) => e.stopPropagation()}
    >
      <p className="text-[18px] font-semibold">{m.manga_reader_end({ volume: volumeLabel(v) })}</p>
      {v.next ? (
        <button
          type="button"
          onClick={onNext}
          className="cursor-pointer rounded-full bg-player-accent px-5 py-2.5 font-semibold text-player-bg transition hover:opacity-90"
        >
          {m.manga_reader_next({ volume: volumeLabel(v.next) })}
        </button>
      ) : (
        <p className="text-[14px] text-player-muted">{m.manga_reader_last()}</p>
      )}
      <Link
        {...back}
        onClick={onLeave}
        className="rounded-full px-5 py-2.5 text-player-muted transition hover:bg-on-scrim/10 hover:text-player-fg"
      >
        {m.manga_reader_back()}
      </Link>
    </div>
  );
}
