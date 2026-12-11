import { useQueryClient } from '@tanstack/react-query';
import { useTitle } from '@/components/ui/use-title';
import { Button } from '@/components/ui/button';
import { Link, useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { $api, api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { cn } from '@/lib/cn';
import { formatEpisode } from '@/lib/format';
import { Progress } from '@/components/ui/progress';
import { watchedFraction } from './progress';
import { PlayerStage } from './player/PlayerStage';
import { m } from '@/paraglide/messages';

type PlayerPageProps = { workId: number; episodeId: number; fromStart: boolean };

const SAVE_EVERY_MS = 10_000;

/** Full-page dark player with the episode list beside it. */
export function PlayerPage({ workId, episodeId, fromStart }: PlayerPageProps) {
  const { data: work } = $api.useSuspenseQuery('get', '/anime/works/{id}', { params: { path: { id: workId } } });
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const episode = work.episodes.find((e) => e.id === episodeId);
  useTitle(episode && formatEpisode(episode.number), work.title);
  const playable = work.episodes.filter((e) => e.available);
  const at = playable.findIndex((e) => e.id === episodeId);
  const next = playable[at + 1];
  const previous = at > 0 ? playable[at - 1] : undefined;
  const goTo = (id: number) => void navigate({ to: '/watch/$workId/$episodeId', params: { workId, episodeId: id } });

  // The phone's lock screen and a headset's buttons show and skip episodes.
  const previousId = previous?.id;
  const followingId = next?.id;
  useEffect(() => {
    if (!('mediaSession' in navigator) || !episode) return;
    const session = navigator.mediaSession;
    session.metadata = new MediaMetadata({
      title: [formatEpisode(episode.number), episode.title].filter(Boolean).join(m.common_title_separator()),
      artist: work.title,
      artwork: work.hasPoster
        ? [{ src: `/api/anime/works/${work.id}/poster?v=${work.imageVersion}&size=small`, sizes: '400x600' }]
        : [],
    });
    const to = (id: number | undefined) =>
      id === undefined
        ? null
        : () => void navigate({ to: '/watch/$workId/$episodeId', params: { workId: work.id, episodeId: id } });
    session.setActionHandler('previoustrack', to(previousId));
    session.setActionHandler('nexttrack', to(followingId));
    return () => {
      session.metadata = null;
      session.setActionHandler('previoustrack', null);
      session.setActionHandler('nexttrack', null);
    };
  }, [episode, work, previousId, followingId, navigate]);

  const playback = $api.useQuery('get', '/anime/episodes/{id}/playback', { params: { path: { id: episodeId } } });
  const [panel, setPanel] = useState(true);
  const playing = useRef(false);

  // The last position seen, with its episode: when switching episodes the
  // old one is saved after the new video has already replaced it.
  const seen = useRef<{ id: number; position: number; duration: number }>(undefined);
  // Near the end, ask for the next episode's playback: it is ready when
  // this one ends, the server having read its file and stored its fonts.
  const nextId = next?.id;
  const prefetched = useRef<number>(undefined);
  const onProgress = useCallback(
    (v: HTMLVideoElement) => {
      playing.current = !v.paused;
      if (Number.isFinite(v.duration) && v.duration > 0) {
        seen.current = { id: episodeId, position: v.currentTime, duration: v.duration };
        if (nextId !== undefined && prefetched.current !== nextId && v.currentTime > v.duration * 0.8) {
          prefetched.current = nextId;
          void queryClient.prefetchQuery(
            $api.queryOptions('get', '/anime/episodes/{id}/playback', { params: { path: { id: nextId } } }),
          );
        }
      }
    },
    [episodeId, nextId, queryClient],
  );
  const save = useCallback((keepalive = false) => {
    const p = seen.current;
    if (!p) return;
    void api.PUT('/anime/episodes/{id}/progress', {
      params: { path: { id: p.id } },
      body: { position: p.position, duration: p.duration },
      keepalive,
    });
  }, []);

  // Save while playing, when leaving the page, and when leaving the route.
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (playing.current) save();
    }, SAVE_EVERY_MS);
    const onHide = () => save(true);
    window.addEventListener('pagehide', onHide);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener('pagehide', onHide);
      save(true);
      void invalidatePaths(queryClient, '/anime');
    };
  }, [save, queryClient]);

  // A long series scrolls its list, on wide screens: keep the episode
  // playing in view.
  const list = useRef<HTMLElement>(null);
  useEffect(() => {
    const box = list.current;
    const current = box?.querySelector<HTMLElement>('[aria-current="page"]');
    if (box && current && box.scrollHeight > box.clientHeight) {
      box.scrollTop = current.offsetTop - box.clientHeight / 2 + current.offsetHeight / 2;
    }
  }, [episodeId, panel]);

  // Switching episodes keeps this page mounted: save the one being left.
  useEffect(() => () => save(true), [episodeId, save]);

  if (!episode?.available) {
    return (
      <PlayerShell title={work.title} subtitle="" workId={workId}>
        <p className="p-6 text-player-muted">{m.player_no_file()}</p>
      </PlayerShell>
    );
  }

  const resumeAt = !fromStart && !episode.finished && episode.position > 0 ? Math.max(0, episode.position - 3) : 0;

  return (
    <PlayerShell
      title={work.title}
      subtitle={formatEpisode(episode.number)}
      workId={workId}
      panelOpen={panel}
      onTogglePanel={() => setPanel((p) => !p)}
    >
      <div className="flex flex-1 flex-wrap content-start gap-4 px-4 pb-4">
        <div className="flex min-w-0 flex-[999_1_640px] flex-col">
          {playback.data ? (
            <PlayerStage
              key={episodeId}
              episodeId={episodeId}
              playback={playback.data}
              startAt={resumeAt}
              onNext={next && (() => goTo(next.id))}
              onPrevious={previous && (() => goTo(previous.id))}
              onProgress={onProgress}
              onPause={() => {
                playing.current = false;
                save();
              }}
              onEnded={() => {
                save();
                if (next) goTo(next.id);
              }}
            />
          ) : (
            <div className="grid aspect-video place-items-center rounded-lg bg-scrim p-8 text-center text-player-muted">
              {playback.error ? errorMessage(playback.error) : m.common_preparing()}
            </div>
          )}
          {playback.data && (
            <p className="mx-0.5 mt-3.5 text-[13px] text-player-muted pointer-coarse:hidden">{m.player_keys()}</p>
          )}
        </div>

        {panel && (
          <aside
            ref={list}
            aria-label={m.anime_episode_list()}
            className="relative flex min-w-0 flex-[1_1_300px] flex-col md:max-w-[360px] gap-1 self-start rounded-lg bg-player-panel p-3 md:max-h-[calc(100dvh-88px)] md:overflow-y-auto"
          >
            <div className="sticky -top-3 z-10 max-md:top-[52px] -mx-3 -mt-3 flex justify-between bg-player-panel px-4.5 pt-4 pb-2.5">
              <span className="font-semibold">{m.anime_episode_list()}</span>
              <span className="text-[13px] text-player-muted">{m.player_playable({ count: playable.length })}</span>
            </div>
            {playable.map((e) => (
              <Link
                key={e.id}
                to="/watch/$workId/$episodeId"
                params={{ workId, episodeId: e.id }}
                aria-current={e.id === episodeId ? 'page' : undefined}
                className={cn(
                  'flex items-center gap-3 rounded-md px-2 py-2 hover:bg-on-scrim/5',
                  e.id === episodeId && 'bg-on-scrim/10',
                )}
              >
                <span
                  className={cn('w-8 tabular-nums', e.id === episodeId ? 'text-player-accent' : 'text-player-muted')}
                >
                  {Number.isInteger(e.number) ? String(e.number).padStart(2, '0') : e.number}
                </span>
                <span className="flex min-w-0 flex-1 flex-col gap-1">
                  <span className="truncate">{e.title || formatEpisode(e.number)}</span>
                  {!e.finished && e.position > 0 && e.id !== episodeId && (
                    <Progress
                      aria-label={m.common_watch_progress()}
                      value={watchedFraction(e.position, e.durationSeconds) * 100}
                      className="bg-on-scrim/15 **:data-[slot=progress-indicator]:bg-player-accent"
                    />
                  )}
                </span>
                <span className="text-xs text-player-muted">{e.finished ? m.player_finished() : ''}</span>
              </Link>
            ))}
          </aside>
        )}
      </div>
    </PlayerShell>
  );
}

type PlayerShellProps = {
  title: string;
  subtitle: string;
  workId: number;
  panelOpen?: boolean;
  onTogglePanel?: () => void;
  children: ReactNode;
};

function PlayerShell({ title, subtitle, workId, panelOpen, onTogglePanel, children }: PlayerShellProps) {
  return (
    <div className="flex min-h-dvh flex-col bg-player-bg text-player-fg">
      <header className="sticky top-0 z-30 flex h-[52px] items-center justify-between gap-3 bg-player-bg px-4">
        <div className="flex min-w-0 items-center gap-2.5">
          <Link
            to="/works/$workId"
            params={{ workId }}
            aria-label={m.player_back()}
            className="grid size-9 place-items-center rounded-md hover:bg-on-scrim/10"
          >
            <svg
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              aria-hidden
            >
              <path d="M15 5l-7 7 7 7" />
            </svg>
          </Link>
          <h1 className="truncate font-semibold">{title}</h1>
          <span className="text-player-muted">{subtitle}</span>
        </div>
        {onTogglePanel && (
          <Button
            variant="ghost"
            onClick={onTogglePanel}
            className="rounded-md px-3 font-normal text-player-fg hover:bg-on-scrim/10 hover:text-player-fg"
          >
            {panelOpen ? m.player_hide_episodes() : m.anime_episode_list()}
          </Button>
        )}
      </header>
      <main className="flex flex-1 flex-col">{children}</main>
    </div>
  );
}
