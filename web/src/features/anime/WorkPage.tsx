import { Facts } from '@/components/ui/facts';
import { pageFrame } from '@/components/ui/page';
import { Link, useRouter, type ToOptions } from '@tanstack/react-router';
import { useTitle } from '@/components/ui/use-title';
import { Badge } from '@/components/ui/badge';
import { useEffect, useState, type ReactNode } from 'react';
import { $api, type Episode, type WorkDetail } from '@/api/client';
import { ShareDialog } from '@/features/shares/ShareDialog';
import { Check, Download, Play } from 'lucide-react';
import { Pills } from '@/components/ui/pills';
import { Progress } from '@/components/ui/progress';
import { cn } from 'cn';
import { formatBytes, formatClock, formatEpisode, upcomingDay } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { EpisodeMenu } from './EpisodeMenu';
import { ImagesDialog } from './ImagesDialog';
import { Poster } from './Poster';
import { R18Image } from '@/components/ui/r18-image';
import { useBlurR18 } from '@/features/auth/blur';
import { episodeSummary, finishedAt, watchedFraction } from './progress';
import { seasonLabel } from './season';
import { Summary } from '@/components/ui/summary';
import { resolution } from './resolution';

type WorkPageProps = { workId: number; canEdit: boolean };

/** A work as a member sees it, with their progress; the admin manages and shares it from here. */
export function WorkPage({ workId, canEdit }: WorkPageProps) {
  const { data: work } = $api.useSuspenseQuery('get', '/anime/works/{id}', { params: { path: { id: workId } } });
  // The player is the heaviest code; fetch it while the page is read, so play starts at once.
  const router = useRouter();
  useEffect(() => {
    void router.loadRouteChunk(router.routesById['/_app/watch/$workId/$episodeId']);
  }, [router]);
  const [choosing, setChoosing] = useState(false);
  const [sharing, setSharing] = useState(false);
  return (
    <>
      <WorkView
        work={work}
        backdrop={`/api/anime/works/${work.id}/backdrop?v=${work.imageVersion}`}
        thumbnail={(id) => `/api/anime/episodes/${id}/thumbnail`}
        watch={(id, t) => ({ to: '/watch/$workId/$episodeId', params: { workId, episodeId: id }, search: { t } })}
        zip={`/api/anime/works/${work.id}/zip`}
        menu={(e, first, className) => (
          <EpisodeMenu episode={e} first={first} canDownload={work.canDownload} className={className} />
        )}
        actions={
          canEdit && (
            <span className="flex">
              <button type="button" onClick={() => setSharing(true)} className={quietAction}>
                {m.common_share()}
              </button>
              <Link to="/admin/anime" search={{ manage: workId }} className={quietAction}>
                {m.works_manage()}
              </Link>
              <button type="button" onClick={() => setChoosing(true)} className={quietAction}>
                {m.work_images_open()}
              </button>
            </span>
          )
        }
      />
      {canEdit && (
        <>
          <ImagesDialog workId={work.id} open={choosing} onClose={() => setChoosing(false)} />
          <ShareDialog
            target={{ kind: 'anime', id: work.id }}
            title={work.title}
            open={sharing}
            onClose={() => setSharing(false)}
          />
        </>
      )}
    </>
  );
}

const quietAction =
  'cursor-pointer rounded-full px-4 py-2.5 text-[13px] text-subtle-foreground transition hover:bg-accent hover:text-foreground';

/** Where an episode card's menu sits: shown on hover, on focus, and always on touch screens. */
const menuPlace =
  'absolute top-2 left-2 opacity-0 transition group-focus-within:opacity-100 group-hover:opacity-100 has-[[aria-expanded=true]]:opacity-100 [@media(hover:none)]:opacity-100';

type WorkViewProps = {
  work: WorkDetail;
  backdrop: string;
  /** The poster, when it does not come from the work's own address. */
  poster?: string;
  thumbnail: (episodeId: number) => string;
  /** Where an episode plays; from second t, or where the viewer left off. */
  watch: (episodeId: number, t?: number) => ToOptions;
  zip: string;
  /** Beside an episode card, drawn with the class given: a menu, or nothing. */
  menu: (episode: Episode, first: boolean, className: string) => ReactNode;
  /** Beside the play buttons. */
  actions?: ReactNode;
  /** Under the play buttons. */
  note?: ReactNode;
};

/** The work under its backdrop, then its episodes as cards. */
export function WorkView({
  work,
  backdrop,
  poster: posterSrc,
  thumbnail,
  watch,
  zip,
  menu,
  actions,
  note,
}: WorkViewProps) {
  useTitle(work.title);
  const total = Math.max(work.total, work.episodes.length);
  const finished = work.episodes.filter((e) => e.finished).length;
  const first = work.episodes.find((e) => e.available);
  // A long series shows its episodes a hundred at a time, from the hundred with the next one.
  const ranges = episodeRanges(work.episodes);
  const nextAt = work.next ? work.episodes.findIndex((e) => e.id === work.next?.id) : -1;
  const [range, setRange] = useState(() => Math.max(0, Math.floor(nextAt / RANGE)));
  const shown = ranges.length > 1 ? work.episodes.slice(range * RANGE, (range + 1) * RANGE) : work.episodes;
  const blur = useBlurR18(work.r18);
  const poster = {
    workId: work.id,
    title: work.title,
    hasPoster: work.hasPoster,
    version: work.imageVersion,
    r18: work.r18,
    src: posterSrc,
  };

  return (
    <div className="relative isolate">
      <div aria-hidden className="absolute inset-x-0 top-0 -z-10 h-[300px] overflow-hidden md:h-[440px]">
        {work.hasBackdrop ? (
          <R18Image blur={blur} src={backdrop} alt="" className="size-full object-cover" />
        ) : (
          <div className="size-full scale-125 opacity-60 blur-3xl saturate-150">
            <Poster {...poster} title="" className="size-full rounded-none" />
          </div>
        )}
        <div className="absolute inset-0 bg-linear-to-b from-background/20 via-background/70 to-background" />
      </div>

      <main id="main" className={cn(pageFrame, 'flex flex-col gap-10 pt-20 pb-24 md:gap-12 md:pt-40')}>
        <section className="flex flex-col gap-5 md:flex-row md:items-end md:gap-10">
          <div className="flex items-end gap-4 md:contents">
            <Poster {...poster} full className="w-[104px] shrink-0 shadow-lift md:w-[230px]" />
            <h1 className="min-w-0 text-[24px] leading-tight font-bold tracking-tight md:hidden">{work.title}</h1>
          </div>
          <div className="flex min-w-0 flex-col gap-4">
            <div className="flex flex-col gap-2">
              <h1 className="hidden text-[44px] leading-tight font-bold tracking-tight md:block">{work.title}</h1>
              <span className="text-[14px] text-muted-foreground">
                <Facts
                  items={[
                    work.season && seasonLabel(work.season),
                    episodeSummary(work),
                    nextAiring(work.episodes),
                    work.originalTitle !== work.title && work.originalTitle,
                  ]}
                />
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-2.5">
              {work.next && (
                <Link
                  {...watch(work.next.id)}
                  className="flex items-center gap-2 rounded-full bg-primary px-5 py-2.5 font-semibold text-primary-foreground transition hover:opacity-90"
                >
                  <Play size={16} fill="currentColor" />
                  {work.resume ? m.anime_resume({ episode: formatEpisode(work.next.number) }) : m.anime_start()}
                </Link>
              )}
              {work.resume && first && (
                <Link
                  {...watch(first.id, 0)}
                  className="rounded-full border border-border bg-background/60 px-5 py-2.5 font-medium backdrop-blur transition hover:bg-accent"
                >
                  {m.anime_from_start()}
                </Link>
              )}
              {work.canDownload && work.episodes.some((e) => e.available) && (
                <a
                  href={zip}
                  download
                  className="flex items-center gap-2 rounded-full border border-border bg-background/60 px-5 py-2.5 font-medium backdrop-blur transition hover:bg-accent"
                >
                  <Download size={16} />
                  {m.anime_download_all()}
                </a>
              )}
              {actions}
            </div>
            {note}
            {finished > 0 && (
              <div className="flex items-center gap-3">
                <Progress
                  aria-label={m.common_watch_progress()}
                  value={(finished / total) * 100}
                  className="w-[220px]"
                />
                <span className="text-[13px] text-subtle-foreground">
                  {m.anime_finished_count({ finished, total })}
                </span>
              </div>
            )}
          </div>
        </section>

        {work.summary && <Summary text={work.summary} />}

        <section className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
            <h2 className="text-lg font-semibold">{m.anime_episode_list()}</h2>
            {ranges.length > 1 && (
              <Pills
                label={m.anime_episode_ranges()}
                options={ranges.map((label, i) => ({ value: i, label }))}
                value={range}
                onChange={setRange}
                className="flex-wrap"
              />
            )}
          </div>
          <div className="grid grid-cols-2 gap-x-3 gap-y-5 sm:gap-x-5 sm:gap-y-6 lg:grid-cols-3 xl:grid-cols-4">
            {shown.map((e) => (
              <EpisodeCard
                key={e.id}
                episode={e}
                first={e.id === first?.id}
                current={e.id === work.next?.id && work.resume}
                to={watch(e.id)}
                thumbnail={thumbnail(e.id)}
                blur={blur}
                menu={menu}
              />
            ))}
          </div>
        </section>
      </main>
    </div>
  );
}

/** How many episodes a long series shows at a time. */
const RANGE = 100;

/** A long series' episodes in hundreds, each named by its first and last number: 「101–200」. */
function episodeRanges(episodes: Episode[]): string[] {
  const ranges: string[] = [];
  for (let i = 0; i < episodes.length; i += RANGE) {
    const part = episodes.slice(i, i + RANGE);
    ranges.push(m.anime_episode_range({ from: String(part[0]!.number), to: String(part.at(-1)!.number) }));
  }
  return ranges;
}

/** When the next episode yet to air comes out, for a show still airing: "第 11 集 12月19日 播出". */
function nextAiring(episodes: Episode[]): string {
  for (const e of episodes) {
    const day = !e.available && upcomingDay(e.airDate);
    if (day) return m.anime_next_airs({ episode: formatEpisode(e.number), date: day });
  }
  return '';
}

type EpisodeCardProps = {
  episode: Episode;
  /** The first episode with a file: nothing comes before it to mark. */
  first: boolean;
  current: boolean;
  to: ToOptions;
  thumbnail: string;
  /** Whether its still is blurred, the work marked R18. */
  blur: boolean;
  menu: WorkViewProps['menu'];
};

function EpisodeCard({ episode: e, first, current, to, thumbnail, blur, menu }: EpisodeCardProps) {
  const number = Number.isInteger(e.number) ? String(e.number).padStart(2, '0') : String(e.number);
  const airs = upcomingDay(e.airDate);
  const info = e.available
    ? [
        e.durationSeconds > 0 ? formatClock(e.durationSeconds) : '',
        resolution(e.width, e.height),
        e.format,
        e.sizeBytes > 0 ? formatBytes(e.sizeBytes) : '',
      ]
        .filter(Boolean)
        .join(m.common_title_separator())
    : airs
      ? m.anime_airs_on({ date: airs })
      : m.anime_no_file();
  const body = (
    <>
      <div
        className={cn(
          'relative aspect-video overflow-hidden rounded-xl',
          // An episode with no file yet is an outline, not a faded copy, so its number stays legible.
          e.available ? 'bg-muted' : 'border border-dashed border-border',
          e.available && 'shadow-card transition duration-200 group-hover:-translate-y-0.5 group-hover:shadow-lift',
          current && 'ring-2 ring-primary',
        )}
      >
        {e.thumbnail ? (
          <R18Image blur={blur} src={thumbnail} alt="" loading="lazy" className="size-full object-cover" />
        ) : (
          <span className="grid size-full place-items-center text-[34px] font-bold text-subtle-foreground tabular-nums">
            {number}
          </span>
        )}
        {e.available && (
          <span className="absolute inset-0 grid place-items-center bg-scrim/0 transition group-hover:bg-scrim/30">
            <span className="grid size-11 place-items-center rounded-full bg-on-scrim/90 text-scrim opacity-0 transition group-hover:opacity-100">
              <Play size={18} fill="currentColor" />
            </span>
          </span>
        )}
        {e.finished && (
          <Badge variant="scrim" className="absolute top-2 right-2">
            <Check size={12} />
            {m.anime_watched()}
          </Badge>
        )}
        {/* Without its file the length is unknown, and a place in it means nothing to play. */}
        {e.available && e.position > 0 && !finishedAt(e.position, e.durationSeconds) && (
          <Progress
            aria-label={m.common_watch_progress()}
            value={watchedFraction(e.position, e.durationSeconds) * 100}
            variant="scrim"
            className="absolute inset-x-0 bottom-0 rounded-none bg-scrim/40"
          />
        )}
      </div>
      <div className="flex flex-col gap-0.5 px-0.5">
        <span className={cn('text-[12px] font-medium', current ? 'text-primary' : 'text-subtle-foreground')}>
          {formatEpisode(e.number)}
          {current &&
            e.available &&
            e.position >= 1 &&
            `${m.common_title_separator()}${m.anime_watched_to({ time: formatClock(e.position) })}`}
        </span>
        {e.title && (
          <span className={cn('line-clamp-2 leading-snug font-medium', !e.available && 'text-subtle-foreground')}>
            {e.title}
          </span>
        )}
        <span className="text-[12px] text-subtle-foreground">{info}</span>
      </div>
    </>
  );
  if (!e.available) return <div className="flex flex-col gap-2.5">{body}</div>;
  // The menu sits beside the link, not in it: a button inside a link is
  // not allowed. It shows on hover, on focus, and always on touch screens.
  return (
    <div className="group relative">
      <Link {...to} className="flex flex-col gap-2.5">
        {body}
      </Link>
      {menu(e, first, menuPlace)}
    </div>
  );
}
