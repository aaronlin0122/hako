import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { $api, api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { cn } from '@/lib/cn';
import { formatEpisode } from '@/lib/format';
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
  const playable = work.episodes.filter((e) => e.available);
  const next = playable[playable.findIndex((e) => e.id === episodeId) + 1];

  const playback = $api.useQuery('get', '/anime/episodes/{id}/playback', { params: { path: { id: episodeId } } });
  const [panel, setPanel] = useState(true);
  const playing = useRef(false);

  // The last position seen, with its episode: when switching episodes the
  // old one is saved after the new video has already replaced it.
  const seen = useRef<{ id: number; position: number; duration: number }>(undefined);
  const onProgress = useCallback(
    (v: HTMLVideoElement) => {
      playing.current = !v.paused;
      if (Number.isFinite(v.duration) && v.duration > 0) {
        seen.current = { id: episodeId, position: v.currentTime, duration: v.duration };
      }
    },
    [episodeId],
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
      <div className="flex flex-1 flex-wrap gap-4 px-4 pb-4">
        <div className="flex min-w-0 flex-[999_1_640px] flex-col">
          {playback.data ? (
            <PlayerStage
              key={episodeId}
              episodeId={episodeId}
              playback={playback.data}
              startAt={resumeAt}
              nextButton={
                next && (
                  <Link
                    to="/watch/$workId/$episodeId"
                    params={{ workId, episodeId: next.id }}
                    aria-label={m.player_next()}
                    className="grid size-10 place-items-center rounded-md hover:bg-white/10"
                  >
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
                      <path d="M5 4l11 8-11 8zM17 5h3v14h-3z" />
                    </svg>
                  </Link>
                )
              }
              onProgress={onProgress}
              onPause={() => {
                playing.current = false;
                save();
              }}
              onEnded={() => {
                save();
                if (next) {
                  void navigate({ to: '/watch/$workId/$episodeId', params: { workId, episodeId: next.id } });
                }
              }}
            />
          ) : (
            <div className="grid aspect-video place-items-center rounded-lg bg-black p-8 text-center text-player-muted">
              {playback.error ? errorMessage(playback.error) : m.common_preparing()}
            </div>
          )}
          <p className="mx-0.5 mt-3.5 text-[13px] text-player-muted">{m.player_keys()}</p>
        </div>

        {panel && (
          <aside
            aria-label={m.anime_episode_list()}
            className="flex max-w-[360px] flex-[1_1_300px] flex-col gap-1 self-start rounded-lg bg-player-panel p-3"
          >
            <div className="flex justify-between px-1.5 pt-1 pb-2.5">
              <span className="font-semibold">{m.anime_episode_list()}</span>
              <span className="text-[13px] text-player-muted">{m.player_playable({ count: playable.length })}</span>
            </div>
            {playable.map((e) => (
              <Link
                key={e.id}
                to="/watch/$workId/$episodeId"
                params={{ workId, episodeId: e.id }}
                className={cn(
                  'flex items-center gap-3 rounded-md px-2 py-2 hover:bg-white/5',
                  e.id === episodeId && 'bg-white/10',
                )}
              >
                <span className={cn('w-8 tabular-nums', e.id === episodeId ? 'text-accent' : 'text-player-muted')}>
                  {Number.isInteger(e.number) ? String(e.number).padStart(2, '0') : e.number}
                </span>
                <span className="min-w-0 flex-1 truncate">{e.title || formatEpisode(e.number)}</span>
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
    <div className="flex min-h-screen flex-col bg-player-bg text-player-fg">
      <div className="flex h-[52px] items-center justify-between gap-3 px-4">
        <div className="flex min-w-0 items-center gap-2.5">
          <Link
            to="/works/$workId"
            params={{ workId }}
            aria-label={m.player_back()}
            className="grid size-9 place-items-center rounded-md hover:bg-white/10"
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
          <span className="truncate font-semibold">{title}</span>
          <span className="text-player-muted">{subtitle}</span>
        </div>
        {onTogglePanel && (
          <button
            type="button"
            onClick={onTogglePanel}
            className="cursor-pointer rounded-md px-3 py-2 hover:bg-white/10"
          >
            {panelOpen ? m.player_hide_episodes() : m.anime_episode_list()}
          </button>
        )}
      </div>
      {children}
    </div>
  );
}
