import { Link, useRouter, type ToOptions } from '@tanstack/react-router';
import { pageFrame } from '@/components/ui/page';
import { BookOpen, Check, Download } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { $api, failureMessage, type Failure, type MangaDetail, type MangaVolume } from '@/api/client';
import { ShareDialog } from '@/features/shares/ShareDialog';
import { Badge } from '@/components/ui/badge';
import { Facts } from '@/components/ui/facts';
import { Progress } from '@/components/ui/progress';
import { Summary } from '@/components/ui/summary';
import { useTitle } from '@/components/ui/use-title';
import { formatBytes } from '@/lib/format';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { Cover } from './Cover';
import { VolumeMenu } from './VolumeMenu';
import { pageLabel, volumeLabel } from './volume';

type SeriesPageProps = { mangaId: number; canEdit: boolean };

/** A series as a member sees it, with their progress; the admin manages and shares it from here. */
export function SeriesPage({ mangaId, canEdit }: SeriesPageProps) {
  const { data: s } = $api.useSuspenseQuery('get', '/manga/series/{id}', { params: { path: { id: mangaId } } });
  const [sharing, setSharing] = useState(false);
  // The reader is its own chunk; fetch it while the page is read, so a volume opens at once.
  const router = useRouter();
  useEffect(() => {
    void router.loadRouteChunk(router.routesById['/_app/read/$volumeId']);
  }, [router]);
  return (
    <>
      <SeriesView
        series={s}
        read={(volumeId) => ({ to: '/read/$volumeId', params: { volumeId } })}
        zip={`/api/manga/series/${s.id}/zip`}
        menu={(v) => <VolumeMenu volume={v} canDownload={s.canDownload} className={menuPlace} />}
        actions={
          canEdit && (
            <>
              <button type="button" onClick={() => setSharing(true)} className={quietAction}>
                {m.common_share()}
              </button>
              <Link to="/admin/manga" search={{ manage: s.id }} className={quietAction}>
                {m.works_manage()}
              </Link>
            </>
          )
        }
      />
      {canEdit && (
        <ShareDialog
          target={{ kind: 'manga', id: s.id }}
          title={s.title}
          open={sharing}
          onClose={() => setSharing(false)}
        />
      )}
    </>
  );
}

const quietAction =
  'cursor-pointer rounded-full px-4 py-2.5 text-[13px] text-subtle-foreground transition hover:bg-accent hover:text-foreground';

/** Where a volume's menu sits on its card: shown on hover, or always on touch. */
export const menuPlace =
  'absolute top-2.5 right-2.5 opacity-0 transition group-focus-within:opacity-100 group-hover:opacity-100 has-[[aria-expanded=true]]:opacity-100 [@media(hover:none)]:opacity-100';

type SeriesViewProps = {
  series: MangaDetail;
  /** Where the cover is, when not the series' own. */
  coverSrc?: string;
  read: (volumeId: number) => ToOptions;
  zip: string;
  /** Beside the volume card: a menu, or nothing. */
  menu: (volume: MangaVolume) => ReactNode;
  actions?: ReactNode;
  /** Below the buttons. */
  note?: ReactNode;
};

/** The series under a blur of its cover, then its volumes. */
export function SeriesView({ series: s, coverSrc, read, zip, menu, actions, note }: SeriesViewProps) {
  useTitle(s.title);
  const ready = s.volumes.filter((v) => v.view === 'ready');
  const finished = s.volumes.filter((v) => v.finished).length;
  const total = Math.max(s.totalVolumes, s.volumes.length);
  const first = ready[0];
  const resume = s.next && (s.next.page > 0 || finished > 0);

  return (
    <div className="relative isolate">
      <div aria-hidden className="absolute inset-x-0 top-0 -z-10 h-[300px] overflow-hidden md:h-[400px]">
        <div className="size-full scale-125 opacity-60 blur-3xl saturate-150">
          <Cover series={{ ...s, title: '' }} src={coverSrc} className="size-full rounded-none" />
        </div>
        <div className="absolute inset-0 bg-linear-to-b from-background/20 via-background/70 to-background" />
      </div>

      <main id="main" className={cn(pageFrame, 'flex flex-col gap-10 pt-20 pb-24 md:gap-12 md:pt-32')}>
        <section className="flex flex-col gap-5 md:flex-row md:items-end md:gap-10">
          <div className="flex items-end gap-4 md:contents">
            <Cover series={s} src={coverSrc} className="w-[104px] shrink-0 shadow-lift md:w-[220px]" />
            <h1 className="min-w-0 text-[24px] leading-tight font-bold tracking-tight md:hidden">{s.title}</h1>
          </div>
          <div className="flex min-w-0 flex-col gap-4">
            <div className="flex flex-col gap-2">
              <h1 className="hidden text-[44px] leading-tight font-bold tracking-tight md:block">{s.title}</h1>
              <span className="text-[14px] text-muted-foreground">
                <Facts
                  items={[
                    s.authors,
                    s.date && s.date.slice(0, 4),
                    m.manga_volume_count({ count: s.volumes.length }),
                    s.originalTitle !== s.title && s.originalTitle,
                  ]}
                />
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-2.5">
              {(s.next ?? first) && (
                <Link
                  {...read(s.next?.volume.id ?? first!.id)}
                  className="flex items-center gap-2 rounded-full bg-primary px-5 py-2.5 font-semibold text-primary-foreground transition hover:opacity-90"
                >
                  <BookOpen size={16} />
                  {s.next
                    ? resume
                      ? m.manga_resume({ volume: volumeLabel(s.next.volume) })
                      : m.manga_start()
                    : m.manga_read_again()}
                </Link>
              )}
              {s.canDownload && s.volumes.length > 0 && (
                <a
                  href={zip}
                  download
                  className="flex items-center gap-2 rounded-full border border-border bg-background/60 px-5 py-2.5 font-medium backdrop-blur transition hover:bg-accent"
                >
                  <Download size={16} />
                  {m.manga_download_all()}
                </a>
              )}
              {actions}
            </div>
            {note}
            {finished > 0 && (
              <div className="flex items-center gap-3">
                <Progress aria-label={m.manga_read_progress()} value={(finished / total) * 100} className="w-[220px]" />
                <span className="text-[13px] text-subtle-foreground">
                  {m.manga_finished_count({ finished, total })}
                </span>
              </div>
            )}
          </div>
        </section>

        {s.summary && <Summary text={s.summary} />}

        <section className="flex flex-col gap-4">
          <h2 className="text-lg font-semibold">{m.manga_volume_list()}</h2>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(220px,1fr))] sm:gap-4">
            {s.volumes.map((v) => (
              <VolumeCard key={v.id} volume={v} current={v.id === s.next?.volume.id} read={read} menu={menu} />
            ))}
          </div>
        </section>
      </main>
    </div>
  );
}

type VolumeCardProps = {
  volume: MangaVolume;
  /** The volume the read button opens. */
  current: boolean;
  read: SeriesViewProps['read'];
  menu: SeriesViewProps['menu'];
};

/** A volume: its number large, how far the reader is, and a menu beside it. */
function VolumeCard({ volume: v, current, read, menu }: VolumeCardProps) {
  const info =
    v.view === 'ready'
      ? [
          v.started && !v.finished ? pageLabel(v.page, v.pages) : m.manga_pages({ count: v.pages }),
          formatBytes(v.sizeBytes),
        ].join(m.common_title_separator())
      : v.view === 'pending'
        ? m.manga_view_pending()
        : m.manga_view_failed({
            reason: failureMessage({ code: (v.viewError || 'comic_unreadable') as Failure['code'] }),
          });
  const body = (
    <>
      <span
        className={cn(
          'text-[22px] leading-tight font-bold tabular-nums',
          v.view !== 'ready' && 'text-subtle-foreground',
        )}
      >
        {volumeLabel(v)}
      </span>
      {v.number > 0 && <span className="line-clamp-1 text-[12px] wrap-anywhere text-subtle-foreground">{v.name}</span>}
      <span className={cn('mt-auto text-[12px]', v.view === 'failed' ? 'text-destructive' : 'text-muted-foreground')}>
        {info}
      </span>
      {v.finished && (
        <Badge variant="secondary" className="absolute right-3 bottom-3">
          <Check size={12} />
          {m.manga_finished()}
        </Badge>
      )}
      {v.started && !v.finished && (
        <Progress
          aria-label={m.manga_read_progress()}
          value={((v.page + 1) / Math.max(1, v.pages)) * 100}
          className="absolute inset-x-0 bottom-0 h-1 rounded-none"
        />
      )}
    </>
  );
  const box = cn(
    'relative flex min-h-[124px] flex-col gap-1 overflow-hidden rounded-xl p-4 pr-12',
    v.view === 'ready' ? 'border border-border-soft bg-card shadow-card' : 'border border-dashed border-border',
    current && 'ring-2 ring-primary',
  );
  // The menu sits beside the link, not in it: a button inside a link is not allowed.
  return (
    <div className="group relative">
      {v.view === 'ready' ? (
        <Link {...read(v.id)} className={cn(box, 'transition duration-200 hover:-translate-y-0.5 hover:shadow-lift')}>
          {body}
        </Link>
      ) : (
        <div className={box}>{body}</div>
      )}
      {v.view === 'ready' && menu(v)}
    </div>
  );
}
