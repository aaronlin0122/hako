import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { api } from '@/api/client';
import { workQuery } from '@/api/queries';
import { cn } from '@/lib/cn';
import { formatClock, formatEpisode } from '@/lib/format';

type PlayerPageProps = { workId: number; episodeId: number; fromStart: boolean };

const SAVE_EVERY_MS = 10_000;
const HIDE_CONTROLS_MS = 3_000;

/** Full-page dark player with the episode list beside it. */
export function PlayerPage({ workId, episodeId, fromStart }: PlayerPageProps) {
  const { data: work } = useSuspenseQuery(workQuery(workId));
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const episode = work.episodes.find((e) => e.id === episodeId);
  const playable = work.episodes.filter((e) => e.available);
  const next = playable[playable.findIndex((e) => e.id === episodeId) + 1];

  const videoRef = useRef<HTMLVideoElement>(null);
  const frameRef = useRef<HTMLDivElement>(null);
  const [playing, setPlaying] = useState(false);
  const [time, setTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [controls, setControls] = useState(true);
  const [panel, setPanel] = useState(true);
  const [error, setError] = useState<string>();

  // The last position seen, with its episode: when switching episodes the
  // old one is saved after the new video has already replaced it.
  const seen = useRef<{ id: number; position: number; duration: number }>(undefined);
  const track = (v: HTMLVideoElement) => {
    if (Number.isFinite(v.duration) && v.duration > 0) {
      seen.current = { id: episodeId, position: v.currentTime, duration: v.duration };
    }
  };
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
      if (videoRef.current && !videoRef.current.paused) save();
    }, SAVE_EVERY_MS);
    const onHide = () => save(true);
    window.addEventListener('pagehide', onHide);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener('pagehide', onHide);
      save(true);
      void queryClient.invalidateQueries({ queryKey: ['anime'] });
    };
  }, [save, queryClient]);

  // Switching episodes keeps this page mounted: save the one being left.
  useEffect(() => () => save(true), [episodeId, save]);

  const toggle = useCallback(() => {
    const v = videoRef.current;
    if (!v) return;
    if (v.paused) void v.play();
    else v.pause();
  }, []);

  const seekBy = useCallback((seconds: number) => {
    const v = videoRef.current;
    if (v) v.currentTime = Math.max(0, Math.min(v.duration || 0, v.currentTime + seconds));
  }, []);

  const fullscreen = useCallback(() => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void frameRef.current?.requestFullscreen();
  }, []);

  // Space pauses, ← → skip 10 seconds, F toggles full screen.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLInputElement && e.target.type !== 'range') return;
      if (e.key === ' ' || e.key === 'k') toggle();
      else if (e.key === 'ArrowLeft') seekBy(-10);
      else if (e.key === 'ArrowRight') seekBy(10);
      else if (e.key === 'f') fullscreen();
      else return;
      e.preventDefault();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [toggle, seekBy, fullscreen]);

  // Controls hide after the mouse rests for a while during playback.
  const hideTimer = useRef<number>(undefined);
  const wake = () => {
    setControls(true);
    window.clearTimeout(hideTimer.current);
    hideTimer.current = window.setTimeout(() => {
      if (videoRef.current && !videoRef.current.paused) setControls(false);
    }, HIDE_CONTROLS_MS);
  };
  useEffect(() => () => window.clearTimeout(hideTimer.current), []);

  if (!episode?.available) {
    return (
      <PlayerShell title={work.title} subtitle="" workId={workId}>
        <p className="p-6 text-player-muted">這一集還沒有檔案。</p>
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
          <div
            ref={frameRef}
            onMouseMove={wake}
            className={cn(
              'relative aspect-video overflow-hidden rounded-lg bg-black',
              !controls && playing && 'cursor-none',
            )}
          >
            <video
              ref={videoRef}
              key={episodeId}
              src={`/api/anime/episodes/${episodeId}/video`}
              autoPlay
              playsInline
              onClick={toggle}
              onDoubleClick={fullscreen}
              onLoadedMetadata={(e) => {
                setDuration(e.currentTarget.duration);
                if (resumeAt > 0) e.currentTarget.currentTime = resumeAt;
                track(e.currentTarget);
              }}
              onTimeUpdate={(e) => {
                setTime(e.currentTarget.currentTime);
                track(e.currentTarget);
              }}
              onPlay={() => {
                setPlaying(true);
                wake();
              }}
              onPause={() => {
                setPlaying(false);
                setControls(true);
                save();
              }}
              onEnded={(e) => {
                track(e.currentTarget);
                save();
                if (next) {
                  void navigate({
                    to: '/watch/$workId/$episodeId',
                    params: { workId, episodeId: next.id },
                  });
                }
              }}
              onError={() =>
                setError(
                  episode.format === 'mkv'
                    ? '瀏覽器沒辦法直接播這個 mkv 檔。下一版會加入自動轉換，現在可以先用 mp4 的版本。'
                    : '影片讀不到，檔案可能被移走或刪掉了。',
                )
              }
              className="size-full"
            />
            {error && (
              <div className="absolute inset-0 grid place-items-center bg-player-bg/90 p-8 text-center text-player-fg">
                {error}
              </div>
            )}
            <div
              className={cn(
                'absolute inset-x-0 bottom-0 flex flex-col gap-2 bg-gradient-to-t from-black/75 to-transparent px-4 pt-7 pb-3 text-player-fg transition-opacity',
                controls || !playing ? 'opacity-100' : 'pointer-events-none opacity-0',
              )}
            >
              <input
                type="range"
                aria-label="播放進度"
                min={0}
                max={duration || 0}
                step={1}
                value={time}
                onChange={(e) => {
                  if (videoRef.current) videoRef.current.currentTime = Number(e.target.value);
                }}
                className="h-1 w-full cursor-pointer accent-accent"
              />
              <div className="flex items-center gap-1.5">
                <IconButton label={playing ? '暫停' : '播放'} onClick={toggle}>
                  {playing ? <path d="M7 5h3v14H7zM14 5h3v14h-3z" /> : <path d="M7 4l13 8-13 8z" />}
                </IconButton>
                {next && (
                  <Link
                    to="/watch/$workId/$episodeId"
                    params={{ workId, episodeId: next.id }}
                    aria-label="下一集"
                    className="grid size-10 place-items-center rounded-md hover:bg-white/10"
                  >
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
                      <path d="M5 4l11 8-11 8zM17 5h3v14h-3z" />
                    </svg>
                  </Link>
                )}
                <span className="ml-1 tabular-nums">
                  {formatClock(time)} / {formatClock(duration)}
                </span>
                <span className="flex-1" />
                <span className="rounded border border-player-line px-1.5 py-0.5 text-xs text-player-muted">
                  直接播放
                </span>
                <IconButton label="全螢幕" onClick={fullscreen}>
                  <path d="M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5" fill="none" stroke="currentColor" strokeWidth="2" />
                </IconButton>
              </div>
            </div>
          </div>
          <p className="mx-0.5 mt-3.5 text-[13px] text-player-muted">空白鍵暫停 · ← → 快轉 10 秒 · F 全螢幕</p>
        </div>

        {panel && (
          <aside
            aria-label="集數"
            className="flex max-w-[360px] flex-[1_1_300px] flex-col gap-1 self-start rounded-lg bg-player-panel p-3"
          >
            <div className="flex justify-between px-1.5 pt-1 pb-2.5">
              <span className="font-semibold">集數</span>
              <span className="text-[13px] text-player-muted">{playable.length} 集可看</span>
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
                <span className="text-xs text-player-muted">{e.finished ? '看完' : ''}</span>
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
            aria-label="返回作品頁"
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
            {panelOpen ? '收起集數' : '集數'}
          </button>
        )}
      </div>
      {children}
    </div>
  );
}

function IconButton({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      className="grid size-10 cursor-pointer place-items-center rounded-md hover:bg-white/10"
    >
      <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
        {children}
      </svg>
    </button>
  );
}
