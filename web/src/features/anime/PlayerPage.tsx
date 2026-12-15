import { useQueryClient } from '@tanstack/react-query';
import { Check, ChevronLeft, ChevronRight } from 'lucide-react';
import { useTitle } from '@/components/ui/use-title';
import { Button, buttonVariants } from '@/components/ui/button';
import { KeysTip } from './KeysTip';
import { CopyMoment } from './CopyMoment';
import { Summary } from '@/components/ui/summary';
import { Link, useLocation, useNavigate, useRouter, type HistoryState, type ToOptions } from '@tanstack/react-router';
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { $api, api, errorMessage, errorStatus, type Episode, type Playback, type WorkDetail } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { cn } from 'cn';
import { formatEpisode } from '@/lib/format';
import { useLeave } from '@/lib/leave';
import { Progress } from '@/components/ui/progress';
import { finishedAt, watchedFraction } from './progress';
import { PlayerStage } from './player/PlayerStage';
import { m } from '@/paraglide/messages';

type PlayerPageProps = {
  workId: number;
  episodeId: number;
  /** The second to start at; absent picks up where the viewer left off. */
  startAt?: number;
};

const SAVE_EVERY_MS = 10_000;
/**
 * How long an episode watched before must play before it is saved: opened
 * for a look and left, it keeps its tick and is not where the viewer picks
 * up from.
 */
const REWATCH_AFTER_S = 30;

/** What the history keeps of the filled player: whether it fills, and the address it was filled on. */
type FillState = { fill?: boolean; fillOf?: string };

/** An episode a member watches, keeping their place. */
export function PlayerPage({ workId, episodeId, startAt }: PlayerPageProps) {
  const { data: work } = $api.useSuspenseQuery('get', '/anime/works/{id}', { params: { path: { id: workId } } });
  const queryClient = useQueryClient();
  const playback = $api.useQuery('get', '/anime/episodes/{id}/playback', { params: { path: { id: episodeId } } });
  // Not the work itself: refetched with new progress, it would make a new
  // source, and a new source saves, leaves and refetches again.
  const poster = work.hasPoster ? `/api/anime/works/${work.id}/poster?v=${work.imageVersion}&size=small` : undefined;
  const source = useMemo<PlayerSource>(
    () => ({
      episode: (id) => `/api/anime/episodes/${id}`,
      fonts: '/api/anime/fonts',
      poster,
      watch: (id) => ({ to: '/watch/$workId/$episodeId', params: { workId, episodeId: id } }),
      back: { to: '/works/$workId', params: { workId } },
      moment: (id, t) => `${location.origin}/watch/${workId}/${id}?t=${t}`,
      prefetch: (id) =>
        void queryClient.prefetchQuery(
          $api.queryOptions('get', '/anime/episodes/{id}/playback', { params: { path: { id } } }),
        ),
      // A save refreshes the list's progress. Each outlives the page: one
      // made as an iPhone pauses the video it puts away goes out with it.
      save: (id, position, duration, leaving) =>
        api
          .PUT('/anime/episodes/{id}/progress', {
            params: { path: { id } },
            body: { position, duration },
            keepalive: true,
          })
          .then(({ error }) => {
            if (error) return false;
            // The list shows each save: an episode the viewer finished is
            // ticked while the next plays.
            void queryClient.invalidateQueries(
              $api.queryOptions('get', '/anime/works/{id}', { params: { path: { id: workId } } }),
            );
            // Leaving refreshed the lists before this last save arrived.
            if (leaving) void invalidatePaths(queryClient, '/anime/home', '/anime/history');
            return true;
          })
          .catch(() => false),
      leave: () => void invalidatePaths(queryClient, '/anime'),
    }),
    [poster, workId, queryClient],
  );
  return <PlayerView work={work} episodeId={episodeId} startAt={startAt} playback={playback} source={source} />;
}

/** Where an episode's files come from, and where the player leads. */
export type PlayerSource = {
  /** Where an episode's files are. */
  episode: (id: number) => string;
  /** Where the fonts attached to the videos are. */
  fonts: string;
  /** The work's poster, small, for the phone's lock screen. */
  poster?: string;
  watch: (id: number) => ToOptions;
  /** The work. */
  back: ToOptions;
  /** A link to second t of an episode, for a friend to land on the same scene. */
  moment: (id: number, t: number) => string;
  /** Asks for an episode's playback ahead of time. */
  prefetch: (id: number) => void;
  /** Records how far the viewer got, when the player may; true once it is recorded. */
  save?: (id: number, position: number, duration: number, leaving: boolean) => Promise<boolean>;
  /** Called on leaving the player. */
  leave?: () => void;
};

type PlayerViewProps = {
  work: WorkDetail;
  episodeId: number;
  startAt?: number;
  playback: { data?: Playback; error: unknown; refetch: () => Promise<unknown> };
  source: PlayerSource;
};

/**
 * The episode playing, what it is, and the episodes to go to: beside the
 * video on a wide screen, under it on a narrow one.
 */
export function PlayerView({ work, episodeId, startAt, playback, source }: PlayerViewProps) {
  const navigate = useNavigate();
  const episode = work.episodes.find((e) => e.id === episodeId);
  useTitle(episode && formatEpisode(episode.number), work.title);
  const playable = work.episodes.filter((e) => e.available);
  // The playable episodes either side of this one, in the work's order:
  // this one need not be playable itself.
  const order = work.episodes.findIndex((e) => e.id === episodeId);
  const next = order < 0 ? undefined : work.episodes.slice(order + 1).find((e) => e.available);
  const previous = order < 0 ? undefined : work.episodes.slice(0, order).findLast((e) => e.available);
  // Filling the window is a step in the history, so going back, Safari's
  // swipe from the edge included, leaves it before it leaves the page. A
  // swipe on the filled player still scrolls the page under it: that is
  // what has Safari fold its own bars away.
  const router = useRouter();
  const { onClick: onLeave } = useLeave(source.back);
  const filled = useLocation({ select: (l) => (l.state as FillState).fill === true });
  const fill = (on: boolean) => {
    const { href, state } = router.history.location;
    if (on) router.history.push(href, { ...state, fill: true, fillOf: href } as HistoryState);
    // Back to the step before filling, unless another episode took its place.
    else if ((state as FillState).fillOf === href) router.history.back();
    else router.history.replace(href, { ...state, fill: false } as HistoryState);
  };
  // The second a link asked for starts this visit only: left in the address,
  // going back to it, or Safari reloading the tab, would start there again
  // and overwrite the place saved since.
  const [asked, setAsked] = useState({ episodeId, at: startAt });
  if (asked.episodeId !== episodeId) setAsked({ episodeId, at: startAt });
  useEffect(() => {
    if (startAt === undefined) return;
    const { href, state } = router.history.location;
    const url = new URL(href, window.location.origin);
    url.searchParams.delete('t');
    router.history.replace(url.pathname + url.search + url.hash, state);
  }, [startAt, router]);
  // Going to another episode while filled, it stays filled, in the place of
  // the one before: leaving the filled player then stays on this episode.
  const goTo = useCallback(
    (id: number) =>
      void navigate({
        ...source.watch(id),
        replace: filled,
        state: filled ? ({ fill: true } as HistoryState) : undefined,
      }),
    [navigate, source, filled],
  );

  // The phone's lock screen and a headset's buttons show and skip episodes.
  // Set again only when what they show changes, not at each save's refetch:
  // the lock screen would blink.
  const previousId = previous?.id;
  const followingId = next?.id;
  const sessionTitle =
    episode && [formatEpisode(episode.number), episode.title].filter(Boolean).join(m.common_title_separator());
  const workTitle = work.title;
  const poster = source.poster;
  useEffect(() => {
    if (!('mediaSession' in navigator) || sessionTitle === undefined) return;
    const session = navigator.mediaSession;
    session.metadata = new MediaMetadata({
      title: sessionTitle,
      artist: workTitle,
      artwork: poster ? [{ src: poster, sizes: '400x600' }] : [],
    });
    const to = (id: number | undefined) => (id === undefined ? null : () => goTo(id));
    session.setActionHandler('previoustrack', to(previousId));
    session.setActionHandler('nexttrack', to(followingId));
    return () => {
      session.metadata = null;
      session.setActionHandler('previoustrack', null);
      session.setActionHandler('nexttrack', null);
    };
  }, [sessionTitle, workTitle, poster, previousId, followingId, goTo]);

  // The episode on the stage. Going to another, the player stays with the
  // last one until the next one's playback is ready, so the one video
  // element carries on: the iPhone's own player and picture-in-picture with it.
  const [stage, setStage] = useState<{ id: number; playback: Playback }>();
  if (playback.data && (stage?.id !== episodeId || stage.playback !== playback.data))
    setStage({ id: episodeId, playback: playback.data });
  const stageId = stage?.id ?? episodeId;

  // The last position seen, with its episode: when switching episodes the
  // old one is saved after the new video has already replaced it.
  const seen = useRef<{ id: number; position: number; duration: number }>(undefined);
  // Whether it has played since it was opened or last saved, and from
  // where: a player left paused, in another tab or on another device, does
  // not send its old place again over newer progress made elsewhere. at is
  // where the last update found it.
  const moved = useRef<{ id: number; from: number; at: number; dirty: boolean }>(undefined);
  // Near the end, ask for the next episode's playback: it is ready when
  // this one ends, the server having read its file and stored its fonts.
  const nextId = next?.id;
  const prefetched = useRef<number>(undefined);
  // Where each episode was last saved on this page: coming back to one,
  // the work may not yet have been refetched with it. A refetched work has
  // them, and what was marked watched since.
  const places = useRef(new Map<number, { position: number; duration: number }>());
  useEffect(() => places.current.clear(), [work]);
  const onProgress = useCallback(
    (v: HTMLVideoElement, storyOver: boolean) => {
      if (Number.isFinite(v.duration) && v.duration > 0) {
        // In an ending with only a preview after it the episode is watched,
        // whether it plays on or the viewer goes to the next one.
        const position = storyOver ? v.duration : v.currentTime;
        seen.current = { id: stageId, position, duration: v.duration };
        if (moved.current?.id !== stageId) moved.current = { id: stageId, from: position, at: position, dirty: false };
        const m = moved.current;
        // A watched episode played again, from its start or a scene in it,
        // is saved only once it has played on a while from there: a glance
        // does not move where it goes on from.
        const place = places.current.get(stageId);
        const watched = place
          ? finishedAt(place.position, place.duration)
          : work.episodes.find((e) => e.id === stageId)?.finished;
        if (watched && Math.abs(position - m.at) > 2) m.from = position;
        m.at = position;
        if (!v.paused && Math.abs(position - m.from) >= (watched ? REWATCH_AFTER_S : 1)) m.dirty = true;
        if (nextId !== undefined && prefetched.current !== nextId && v.currentTime > v.duration * 0.8) {
          prefetched.current = nextId;
          source.prefetch(nextId);
        }
      }
    },
    [stageId, nextId, source, work.episodes],
  );
  // A save that does not get through is made again at the next one.
  const save = useCallback(
    (leaving = false) => {
      const p = seen.current;
      const m = moved.current;
      if (!p || m?.id !== p.id || !m.dirty) return;
      Object.assign(m, { from: p.position, dirty: false });
      places.current.set(p.id, { position: p.position, duration: p.duration });
      void source.save?.(p.id, p.position, p.duration, leaving).then((ok) => {
        if (!ok && moved.current === m) m.dirty = true;
      });
    },
    [source],
  );

  // Save while playing, when leaving the page, and when leaving the route.
  useEffect(() => {
    const timer = window.setInterval(() => save(), SAVE_EVERY_MS);
    // An iPhone often closes a page in the background without pagehide.
    const onHide = () => save(true);
    const onHidden = () => {
      if (document.visibilityState === 'hidden') save(true);
    };
    window.addEventListener('pagehide', onHide);
    document.addEventListener('visibilitychange', onHidden);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener('pagehide', onHide);
      document.removeEventListener('visibilitychange', onHidden);
      source.leave?.();
    };
  }, [save, source]);

  // On a wide screen the list scrolls beside the video: keep the episode
  // playing in view.
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const box = list.current;
    const current = box?.querySelector<HTMLElement>('[aria-current="page"]');
    if (box && current && box.scrollHeight > box.clientHeight) {
      box.scrollTop = current.offsetTop - box.clientHeight / 2 + current.offsetHeight / 2;
    }
  }, [episodeId]);

  // Switching episodes keeps this page mounted: save the one being left,
  // and the last one on leaving the page.
  useEffect(() => () => save(true), [episodeId, save]);

  const staged = work.episodes.find((e) => e.id === stageId);
  const place = places.current.get(stageId);
  // Where it was left, watched or not: one watched again and stopped
  // before its end goes on from there; one played to its end starts over.
  const left = place ?? { position: staged?.position ?? 0, duration: staged?.duration ?? 0 };
  const resumeAt =
    (stageId === episodeId && asked.episodeId === episodeId ? asked.at : undefined) ??
    (left.position > 0 && !finishedAt(left.position, left.duration) ? Math.max(0, left.position - 3) : 0);
  const momentLink = () => {
    const p = seen.current;
    return source.moment(episodeId, p?.id === episodeId ? Math.floor(p.position) : 0);
  };

  // A refetch that fails while the episode plays, as the connection comes
  // back on returning to the tab, leaves it playing; a login or link that
  // has ended, or an episode that is gone, does not.
  const status = errorStatus(playback.error);
  const lost = Boolean(playback.error) && (!playback.data || status === 401 || status === 403 || status === 404);
  const onStage = episode?.available && stage && !lost;
  const refetch = playback.refetch;
  const onDenied = useCallback(() => void refetch(), [refetch]);

  // The episodes either side of the one on the stage: going on, the last
  // stays there until the next one's playback is ready, and its buttons
  // and card must not offer the one after that.
  const stageAt = playable.findIndex((e) => e.id === stageId);
  const stageNext = stageAt >= 0 ? playable[stageAt + 1] : next;
  const stagePrevious = stageAt > 0 ? playable[stageAt - 1] : stageAt < 0 ? previous : undefined;

  // A phone held sideways has room for the picture alone: as tall as the
  // screen under the site's header (4rem and its border), and scrolled to,
  // controls and all.
  const frame = useRef<HTMLDivElement>(null);
  const playerIn = Boolean(onStage);
  useEffect(() => {
    const short = window.matchMedia('(orientation: landscape) and (max-height: 500px)');
    const show = () => {
      if (short.matches) frame.current?.scrollIntoView({ block: 'start' });
    };
    // After the router has put the new page at its top.
    const timer = window.setTimeout(show, 150);
    short.addEventListener('change', show);
    return () => {
      window.clearTimeout(timer);
      short.removeEventListener('change', show);
    };
    // Again once the player is in, the page then long enough to scroll.
  }, [playerIn]);

  let shown: ReactNode;
  // Not an episode of this work at all: an address typed or cut short.
  if (!episode) shown = <StageNote>{m.error_episode_not_found()}</StageNote>;
  else if (!episode.available) shown = <StageNote>{m.player_no_file()}</StageNote>;
  else if (!onStage)
    shown = (
      <StageNote>
        {lost ? (
          <span className="flex flex-col items-center gap-4">
            {errorMessage(playback.error)}
            {/* Gone or not allowed stays so; anything else may pass. */}
            {status !== 401 && status !== 403 && status !== 404 && (
              <Button variant="outline" onClick={() => void refetch()}>
                {m.common_retry()}
              </Button>
            )}
          </span>
        ) : (
          m.common_preparing()
        )}
      </StageNote>
    );
  else
    shown = (
      <PlayerStage
        workId={work.id}
        base={source.episode(stage.id)}
        fontBase={source.fonts}
        playback={stage.playback}
        startAt={resumeAt}
        // Another episode chosen while this one ends: the countdown on the
        // stage does not take the viewer elsewhere.
        onNext={stageNext && (() => stageId === episodeId && goTo(stageNext.id))}
        nextLabel={
          stageNext &&
          [formatEpisode(stageNext.number), stageNext.title].filter(Boolean).join(m.common_title_separator())
        }
        onPrevious={stagePrevious && (() => goTo(stagePrevious.id))}
        onProgress={onProgress}
        onPause={() => save()}
        filled={filled}
        onFill={fill}
        onDenied={onDenied}
        finale={{
          title: m.player_finished({ title: work.title }),
          note: playable.length < work.total ? m.player_finished_more() : undefined,
          action: (className) => (
            <Link {...source.back} onClick={onLeave} className={cn(buttonVariants(), className)}>
              {m.player_back_to_work()}
            </Link>
          ),
        }}
      />
    );

  return (
    <main
      id="main"
      className="mx-auto grid w-full max-w-[1320px] grid-cols-1 gap-6 pb-16 md:px-10 md:pt-6 lg:grid-cols-[minmax(0,1fr)_340px] lg:gap-8"
    >
      <div className="flex min-w-0 flex-col gap-5">
        {/* Edge to edge on a phone, a framed screen on anything wider; filling the
            window where the player cannot go full screen itself, between episodes too. */}
        <div
          ref={frame}
          data-slot="player-frame"
          className={
            filled && onStage
              ? 'fixed inset-0 z-40 flex flex-col justify-center bg-scrim pt-[env(safe-area-inset-top)] pr-[env(safe-area-inset-right)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)]'
              : 'md:overflow-hidden md:rounded-xl md:shadow-lift short-landscape:mx-auto short-landscape:w-full short-landscape:max-w-[calc((100dvh-4rem-1px)*16/9)] short-landscape:scroll-mt-[calc(4rem+1px)]'
          }
        >
          {shown}
        </div>
        <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 px-5 md:px-0">
          <div className="flex min-w-0 flex-col gap-1">
            <Link
              {...source.back}
              onClick={onLeave}
              className="self-start text-[13px] font-medium text-subtle-foreground hover:text-foreground pointer-coarse:-my-2.5 pointer-coarse:py-2.5"
            >
              {work.title}
            </Link>
            <h1 className="text-xl leading-snug font-semibold">
              {episode && formatEpisode(episode.number)}
              {episode?.title && <span className="ml-2 font-normal text-muted-foreground">{episode.title}</span>}
            </h1>
          </div>
          <div className="flex items-center gap-2">
            <span className="pointer-coarse:hidden">
              <KeysTip />
            </span>
            <CopyMoment link={momentLink} />
            {/* Not focused by a click: Space would press it again instead of pausing. */}
            <Button
              variant="outline"
              size="sm"
              disabled={!previous}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => previous && goTo(previous.id)}
            >
              <ChevronLeft />
              {m.player_previous()}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={!next}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => next && goTo(next.id)}
            >
              {m.player_next()}
              <ChevronRight />
            </Button>
          </div>
        </div>
        {episode?.summary && (
          <div className="px-5 md:px-0">
            <Summary key={episode.id} text={episode.summary} lines={3} className="text-[14px]" />
          </div>
        )}
      </div>

      <section
        aria-label={m.anime_episode_list()}
        className="flex min-w-0 flex-col gap-3 self-start px-5 md:px-0 lg:sticky lg:top-24"
      >
        <div className="flex items-baseline justify-between px-1">
          <h2 className="font-semibold">{m.anime_episode_list()}</h2>
          <span className="text-[13px] text-subtle-foreground">{m.player_playable({ count: playable.length })}</span>
        </div>
        <div
          ref={list}
          className="relative -mx-1 flex flex-col gap-1 px-1 lg:max-h-[calc(100dvh-10rem)] lg:overflow-y-auto"
        >
          {playable.map((e) => (
            <EpisodeRow
              key={e.id}
              episode={e}
              to={source.watch(e.id)}
              thumbnail={`${source.episode(e.id)}/thumbnail`}
              current={e.id === episodeId}
            />
          ))}
        </div>
      </section>
    </main>
  );
}

/** Where the video goes, while there is none to show. */
function StageNote({ children }: { children: ReactNode }) {
  return (
    <div className="grid aspect-video place-items-center bg-muted p-8 text-center text-muted-foreground">
      {children}
    </div>
  );
}

type EpisodeRowProps = { episode: Episode; to: ToOptions; thumbnail: string; current: boolean };

/** One episode in the list: its still, its number and title, how far along. */
function EpisodeRow({ episode: e, to, thumbnail, current }: EpisodeRowProps) {
  const number = Number.isInteger(e.number) ? String(e.number).padStart(2, '0') : String(e.number);
  const [broken, setBroken] = useState(false);
  return (
    <Link
      {...to}
      aria-current={current ? 'page' : undefined}
      className={cn(
        'flex items-center gap-3 rounded-lg p-1.5 transition-colors',
        current ? 'bg-primary-muted' : 'hover:bg-accent',
      )}
    >
      <span
        className={cn(
          'relative aspect-video w-28 shrink-0 overflow-hidden rounded-md bg-muted',
          current && 'ring-2 ring-primary',
        )}
      >
        {e.thumbnail && !broken ? (
          // A still gone from the cache since the list was made: the number instead.
          <img
            src={thumbnail}
            alt=""
            loading="lazy"
            onError={() => setBroken(true)}
            className="size-full object-cover"
          />
        ) : (
          <span className="grid size-full place-items-center text-lg font-bold text-subtle-foreground tabular-nums">
            {number}
          </span>
        )}
        {!current && !e.finished && e.position > 0 && (
          <Progress
            aria-label={m.common_watch_progress()}
            value={watchedFraction(e.position, e.durationSeconds) * 100}
            variant="scrim"
            className="absolute inset-x-0 bottom-0 rounded-none bg-scrim/40"
          />
        )}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className={cn('text-[12px] font-medium', current ? 'text-primary' : 'text-subtle-foreground')}>
          {formatEpisode(e.number)}
        </span>
        {e.title && <span className="line-clamp-2 text-[13px] leading-snug font-medium">{e.title}</span>}
        {e.finished && (
          <span className="flex items-center gap-1 text-[12px] text-subtle-foreground">
            <Check size={12} aria-hidden />
            {m.anime_watched()}
          </span>
        )}
      </span>
    </Link>
  );
}
