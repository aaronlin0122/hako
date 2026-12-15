import { Link } from '@tanstack/react-router';
import { SkipBack, SkipForward, X } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { Button } from '@/components/ui/button';
import { cn } from 'cn';
import { ownsSession, useMediaPosition } from '@/lib/media-session';
import { m } from '@/paraglide/messages';
import { AlbumCover } from './AlbumCover';
import { attachAudio, closeMusic, musicFailed, playAt, useMusic } from './player';

/**
 * The music playing, in a bar at the foot of every page: it keeps playing
 * from page to page, and with the screen locked, whose lock screen shows the
 * track and skips with its own buttons. Another video or song starting
 * pauses it.
 */
export function MusicBar() {
  const audioRef = useRef<HTMLAudioElement>(null);
  const { queue, index, failed } = useMusic();
  const track = queue[index];
  const hasPrevious = index > 0;
  const hasNext = index >= 0 && index < queue.length - 1;

  useEffect(() => {
    attachAudio(audioRef.current);
    return () => {
      closeMusic();
      attachAudio(null);
    };
  }, []);

  // One thing plays at a time.
  useEffect(() => {
    const pause = (e: Event) => {
      const audio = audioRef.current;
      if (audio && e.target !== audio && e.target instanceof HTMLMediaElement) audio.pause();
    };
    document.addEventListener('play', pause, true);
    return () => document.removeEventListener('play', pause, true);
  }, []);

  // The lock screen names the track once it plays, and skips through the list.
  useEffect(() => {
    const audio = audioRef.current;
    if (!track || !audio || !('mediaSession' in navigator)) return;
    const claim = () => {
      const session = navigator.mediaSession;
      session.metadata = new MediaMetadata({
        title: track.title,
        album: track.albumTitle,
        artwork: [{ src: `/api/music/albums/${track.albumId}/cover` }],
      });
      session.setActionHandler('previoustrack', hasPrevious ? () => playAt(index - 1) : null);
      session.setActionHandler('nexttrack', hasNext ? () => playAt(index + 1) : null);
    };
    if (ownsSession(audio) && !audio.paused) claim();
    audio.addEventListener('play', claim);
    return () => audio.removeEventListener('play', claim);
  }, [track, index, hasPrevious, hasNext]);
  useMediaPosition(audioRef);

  return (
    <div
      role="region"
      aria-label={m.music_player()}
      hidden={!track}
      className="sticky bottom-4 z-20 mx-auto mt-6 flex w-[calc(100%-2.5rem)] max-w-[960px] flex-col gap-2 rounded-2xl border border-border bg-card/95 p-3 shadow-lg backdrop-blur-xl max-md:bottom-[calc(4.25rem+env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:gap-3"
    >
      <div className="flex min-w-0 items-center gap-3 sm:w-72 sm:shrink-0">
        {track && (
          <Link to="/music/$albumId" params={{ albumId: track.albumId }} className="shrink-0" tabIndex={-1}>
            <AlbumCover album={{ id: track.albumId, r18: false }} className="size-10 rounded-md" />
          </Link>
        )}
        <div className="flex min-w-0 flex-1 flex-col">
          <p className="truncate text-[14px] font-medium">{track?.title}</p>
          {track && (
            <Link
              to="/music/$albumId"
              params={{ albumId: track.albumId }}
              className="truncate text-[12px] text-subtle-foreground hover:text-foreground"
            >
              {track.albumTitle}
            </Link>
          )}
        </div>
        {queue.length > 1 && (
          <span className="shrink-0 text-[12px] text-subtle-foreground tabular-nums">
            {m.music_position({ index: index + 1, count: queue.length })}
          </span>
        )}
      </div>
      <div className="flex items-center gap-1">
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={!hasPrevious}
          onClick={() => playAt(index - 1)}
          aria-label={m.music_previous()}
        >
          <SkipBack />
        </Button>
        <audio
          ref={audioRef}
          controls
          controlsList="nodownload"
          onEnded={() => playAt(index + 1)}
          onError={() => track && musicFailed()}
          className={cn('h-10 min-w-0 flex-1', failed && 'hidden')}
        />
        {failed && (
          <p role="alert" className="min-w-0 flex-1 text-[13px] text-muted-foreground">
            {m.music_unplayable()}
          </p>
        )}
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={!hasNext}
          onClick={() => playAt(index + 1)}
          aria-label={m.music_next()}
        >
          <SkipForward />
        </Button>
        <Button variant="ghost" size="icon-sm" onClick={closeMusic} aria-label={m.music_close()}>
          <X />
        </Button>
      </div>
    </div>
  );
}
