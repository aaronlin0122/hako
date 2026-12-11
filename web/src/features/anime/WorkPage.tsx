import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, type Episode } from '@/api/client';
import { cn } from '@/lib/cn';
import { formatBytes, formatClock, formatEpisode } from '@/lib/format';
import { ImagesDialog } from './ImagesDialog';
import { Poster } from './Poster';
import { seasonLabel } from './season';
import { ProgressBar } from '@/components/ui/progress-bar';
import { episodeSummary } from './progress';
import { m } from '@/paraglide/messages';

type WorkPageProps = { workId: number; canEdit: boolean };

/** Poster and play buttons on the left, details and episodes on the right, under a faded backdrop. */
export function WorkPage({ workId, canEdit }: WorkPageProps) {
  const { data: work } = $api.useSuspenseQuery('get', '/anime/works/{id}', { params: { path: { id: workId } } });
  const finished = work.episodes.filter((e) => e.finished).length;
  const first = work.episodes.find((e) => e.available);
  const params = (e: { id: number }) => ({ workId: work.id, episodeId: e.id });
  const [choosing, setChoosing] = useState(false);

  return (
    <div className="relative isolate">
      {work.hasBackdrop && (
        <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[420px] overflow-hidden">
          <img
            src={`/api/anime/works/${work.id}/backdrop?v=${work.imageVersion}`}
            alt=""
            className="size-full object-cover object-top opacity-30"
          />
          <div className="absolute inset-0 bg-linear-to-b from-bg/30 via-bg/75 to-bg" />
        </div>
      )}
      <main className="mx-auto flex max-w-[1240px] flex-wrap items-start gap-14 px-6 pt-6 pb-24 md:px-12">
        <aside className="flex w-full flex-col gap-4 md:sticky md:top-6 md:w-[300px] md:flex-none">
          <Poster
            workId={work.id}
            title={work.title}
            hasPoster={work.hasPoster}
            version={work.imageVersion}
            className="w-[180px] shadow-lg md:w-full"
          />
          {work.next && (
            <Link
              to="/watch/$workId/$episodeId"
              params={params(work.next)}
              className="flex items-center justify-center gap-2 rounded-lg bg-primary p-3 font-medium text-on-primary hover:opacity-90"
            >
              <svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
                <path d="M7 4l13 8-13 8z" />
              </svg>
              {work.resume ? m.anime_resume({ episode: formatEpisode(work.next.number) }) : m.anime_start()}
            </Link>
          )}
          {work.resume && first && (
            <Link
              to="/watch/$workId/$episodeId"
              params={params(first)}
              search={{ from: 'start' }}
              className="rounded-lg border border-line p-2.5 text-center hover:bg-hover"
            >
              {m.anime_from_start()}
            </Link>
          )}
          {canEdit && (
            <button
              type="button"
              onClick={() => setChoosing(true)}
              className="cursor-pointer self-center text-[13px] text-fg-subtle underline-offset-4 hover:text-fg hover:underline"
            >
              {m.work_images_open()}
            </button>
          )}
        </aside>

        <article className="flex min-w-0 flex-[1_1_520px] flex-col gap-7">
          <div className="flex flex-col gap-3">
            <h1 className="text-[44px] leading-[1.15] font-bold tracking-[-0.01em]">{work.title}</h1>
            <span className="text-[15px] text-fg-muted">
              {[work.season && seasonLabel(work.season), episodeSummary(work), work.originalTitle]
                .filter(Boolean)
                .join(' · ')}
            </span>
          </div>
          {finished > 0 && (
            <div className="flex items-center gap-3.5">
              <ProgressBar value={finished / Math.max(work.total, work.episodes.length)} className="flex-[0_1_280px]" />
              <span className="text-fg-muted">
                {m.anime_finished_count({ finished, total: Math.max(work.total, work.episodes.length) })}
              </span>
            </div>
          )}
          {work.summary && (
            <p className="max-w-[640px] text-[15px] leading-[1.8] whitespace-pre-line text-fg-muted">{work.summary}</p>
          )}

          <section className="flex flex-col">
            <div className="mb-1 flex items-baseline gap-4 border-b border-line pb-2.5">
              <h2 className="text-xl font-semibold">{m.anime_episode_list()}</h2>
            </div>
            {work.episodes.map((e) => (
              <EpisodeRow key={e.id} episode={e} current={e.id === work.next?.id && work.resume} params={params(e)} />
            ))}
          </section>
        </article>
      </main>
      {canEdit && <ImagesDialog workId={work.id} open={choosing} onClose={() => setChoosing(false)} />}
    </div>
  );
}

type EpisodeRowProps = {
  episode: Episode;
  current: boolean;
  params: { workId: number; episodeId: number };
};

function EpisodeRow({ episode: e, current, params }: EpisodeRowProps) {
  const number = (
    <span
      className={cn('w-10 text-lg tabular-nums', current ? 'text-accent' : 'text-fg-faint')}
      aria-label={formatEpisode(e.number)}
    >
      {Number.isInteger(e.number) ? String(e.number).padStart(2, '0') : e.number}
    </span>
  );
  const info = e.available
    ? [e.durationSeconds > 0 ? formatClock(e.durationSeconds) : '', e.format, formatBytes(e.sizeBytes)]
        .filter(Boolean)
        .join(' · ')
    : m.anime_no_file();
  const state = e.finished
    ? m.anime_watched()
    : e.position > 0
      ? m.anime_watched_to({ time: formatClock(e.position) })
      : '';
  const body = (
    <>
      {number}
      {e.thumbnail && (
        <img
          src={`/api/anime/episodes/${e.id}/thumbnail`}
          alt=""
          loading="lazy"
          className="hidden aspect-video w-28 shrink-0 rounded object-cover sm:block"
        />
      )}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className={cn('font-medium', !e.available && 'text-fg-subtle')}>
          {e.title || formatEpisode(e.number)}
        </span>
        <span className="text-[13px] text-fg-subtle">{info}</span>
      </span>
      <span className={cn('w-24 text-right text-[13px]', current ? 'text-accent' : 'text-fg-subtle')}>{state}</span>
    </>
  );
  const row = cn('flex items-center gap-5 rounded-md border-b border-line-soft px-3 py-3.5', current && 'bg-surface');
  if (!e.available) return <div className={row}>{body}</div>;
  return (
    <Link to="/watch/$workId/$episodeId" params={params} className={cn(row, 'hover:bg-hover')}>
      {body}
    </Link>
  );
}
