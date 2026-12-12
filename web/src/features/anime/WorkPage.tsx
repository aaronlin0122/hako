import { Link, useRouter } from '@tanstack/react-router';
import { useTitle } from '@/components/ui/use-title';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useEffect, useState } from 'react';
import { $api, type Episode } from '@/api/client';
import { Check, Play } from 'lucide-react';
import { Progress } from '@/components/ui/progress';
import { cn } from 'cn';
import { tidyLines } from '@/lib/text';
import { formatBytes, formatClock, formatEpisode, upcomingDay } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { EpisodeMenu } from './EpisodeMenu';
import { ImagesDialog } from './ImagesDialog';
import { Poster } from './Poster';
import { episodeSummary, watchedFraction } from './progress';
import { seasonLabel } from './season';

type WorkPageProps = { workId: number; canEdit: boolean };

/** The work under its backdrop, then its episodes as cards. */
export function WorkPage({ workId, canEdit }: WorkPageProps) {
  const { data: work } = $api.useSuspenseQuery('get', '/anime/works/{id}', { params: { path: { id: workId } } });
  useTitle(work.title);
  // The player is the heaviest code; fetch it while the page is read, so play starts at once.
  const router = useRouter();
  useEffect(() => {
    void router.loadRouteChunk(router.routesById['/_app/watch/$workId/$episodeId']);
  }, [router]);
  const total = Math.max(work.total, work.episodes.length);
  const finished = work.episodes.filter((e) => e.finished).length;
  const first = work.episodes.find((e) => e.available);
  const params = (e: { id: number }) => ({ workId: work.id, episodeId: e.id });
  const [choosing, setChoosing] = useState(false);
  const poster = { workId: work.id, title: work.title, hasPoster: work.hasPoster, version: work.imageVersion };

  return (
    <div className="relative isolate">
      <div aria-hidden className="absolute inset-x-0 top-0 -z-10 h-[300px] overflow-hidden md:h-[440px]">
        {work.hasBackdrop ? (
          <img
            src={`/api/anime/works/${work.id}/backdrop?v=${work.imageVersion}`}
            alt=""
            className="size-full object-cover"
          />
        ) : (
          <div className="size-full scale-125 opacity-60 blur-3xl saturate-150">
            <Poster {...poster} title="" className="size-full rounded-none" />
          </div>
        )}
        <div className="absolute inset-0 bg-linear-to-b from-background/20 via-background/70 to-background" />
      </div>

      <main className="mx-auto flex max-w-[1320px] flex-col gap-10 px-5 pt-20 pb-24 md:gap-12 md:px-10 md:pt-40">
        <section className="flex flex-col gap-5 md:flex-row md:items-end md:gap-10">
          <div className="flex items-end gap-4 md:contents">
            <Poster {...poster} full className="w-[104px] shrink-0 shadow-lift md:w-[230px]" />
            <h1 className="min-w-0 text-[24px] leading-tight font-bold tracking-tight md:hidden">{work.title}</h1>
          </div>
          <div className="flex min-w-0 flex-col gap-4">
            <div className="flex flex-col gap-2">
              <h1 className="hidden text-[44px] leading-tight font-bold tracking-tight md:block">{work.title}</h1>
              <span className="text-[14px] text-muted-foreground">
                {[
                  work.season && seasonLabel(work.season),
                  episodeSummary(work),
                  nextAiring(work.episodes),
                  work.originalTitle,
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-2.5">
              {work.next && (
                <Link
                  to="/watch/$workId/$episodeId"
                  params={params(work.next)}
                  className="flex items-center gap-2 rounded-full bg-primary px-5 py-2.5 font-semibold text-primary-foreground transition hover:opacity-90"
                >
                  <Play size={16} fill="currentColor" />
                  {work.resume ? m.anime_resume({ episode: formatEpisode(work.next.number) }) : m.anime_start()}
                </Link>
              )}
              {work.resume && first && (
                <Link
                  to="/watch/$workId/$episodeId"
                  params={params(first)}
                  search={{ t: 0 }}
                  className="rounded-full border border-border bg-background/60 px-5 py-2.5 font-medium backdrop-blur transition hover:bg-accent"
                >
                  {m.anime_from_start()}
                </Link>
              )}
              {canEdit && (
                <span className="flex">
                  <Link
                    to="/admin/anime"
                    search={{ manage: workId }}
                    className="rounded-full px-4 py-2.5 text-[13px] text-subtle-foreground transition hover:bg-accent hover:text-foreground"
                  >
                    {m.works_manage()}
                  </Link>
                  <Button
                    variant="ghost"
                    onClick={() => setChoosing(true)}
                    className="text-[13px] text-subtle-foreground"
                  >
                    {m.work_images_open()}
                  </Button>
                </span>
              )}
            </div>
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
          <h2 className="text-lg font-semibold">{m.anime_episode_list()}</h2>
          <div className="grid grid-cols-2 gap-x-3 gap-y-5 sm:gap-x-5 sm:gap-y-6 lg:grid-cols-3 xl:grid-cols-4">
            {work.episodes.map((e) => (
              <EpisodeCard
                key={e.id}
                episode={e}
                first={e.id === first?.id}
                current={e.id === work.next?.id && work.resume}
                params={params(e)}
              />
            ))}
          </div>
        </section>
      </main>
      {canEdit && <ImagesDialog workId={work.id} open={choosing} onClose={() => setChoosing(false)} />}
    </div>
  );
}

/** When the next episode yet to air comes out, for a show still airing: "第 11 集 12月19日 播出". */
function nextAiring(episodes: Episode[]): string {
  for (const e of episodes) {
    const day = !e.available && upcomingDay(e.airDate);
    if (day) return m.anime_next_airs({ episode: formatEpisode(e.number), date: day });
  }
  return '';
}

/** The summary, folded to a few lines until asked for. */
function Summary({ text: raw }: { text: string }) {
  const [open, setOpen] = useState(false);
  const text = tidyLines(raw);
  const long = text.length > 180;
  return (
    <div className="flex max-w-[760px] flex-col items-start gap-1.5">
      <p
        className={cn(
          'text-[15px] leading-[1.85] whitespace-pre-line text-muted-foreground',
          long && !open && 'line-clamp-4',
        )}
      >
        {text}
      </p>
      {long && (
        <Button
          variant="link"
          onClick={() => setOpen((o) => !o)}
          className="h-auto self-start p-0 text-[13px] text-subtle-foreground hover:text-foreground"
        >
          {open ? m.common_show_less() : m.common_show_more()}
        </Button>
      )}
    </div>
  );
}

type EpisodeCardProps = {
  episode: Episode;
  /** The first episode with a file: nothing comes before it to mark. */
  first: boolean;
  current: boolean;
  params: { workId: number; episodeId: number };
};

const lineCounts = [2160, 1440, 1080, 720, 480, 360];

// resolution names a picture by its usual line count, reading a letterboxed
// 1920×800 film as 1080p and a 4:3 1440×1080 one as 1080p as well.
function resolution(width: number, height: number) {
  const lines = Math.max(height, (width * 9) / 16);
  const n = lineCounts.find((c) => lines >= c * 0.9);
  if (!n) return '';
  return n === 2160 ? m.anime_resolution_4k() : m.anime_resolution({ lines: n });
}

function EpisodeCard({ episode: e, first, current, params }: EpisodeCardProps) {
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
        .join(' · ')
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
          <img src={`/api/anime/episodes/${e.id}/thumbnail`} alt="" loading="lazy" className="size-full object-cover" />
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
        {!e.finished && e.position > 0 && (
          <Progress
            aria-label={m.common_watch_progress()}
            value={watchedFraction(e.position, e.durationSeconds) * 100}
            className="absolute inset-x-0 bottom-0 rounded-none bg-scrim/40"
          />
        )}
      </div>
      <div className="flex flex-col gap-0.5 px-0.5">
        <span className={cn('text-[12px] font-medium', current ? 'text-primary' : 'text-subtle-foreground')}>
          {formatEpisode(e.number)}
          {current && ` · ${m.anime_watched_to({ time: formatClock(e.position) })}`}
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
      <Link to="/watch/$workId/$episodeId" params={params} className="flex flex-col gap-2.5">
        {body}
      </Link>
      <EpisodeMenu
        episode={e}
        first={first}
        className="absolute top-2 left-2 opacity-0 transition group-focus-within:opacity-100 group-hover:opacity-100 has-[[aria-expanded=true]]:opacity-100 [@media(hover:none)]:opacity-100"
      />
    </div>
  );
}
