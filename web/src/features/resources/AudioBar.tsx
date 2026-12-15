import { Download, SkipBack, SkipForward, X } from 'lucide-react';
import { useEffect, useRef, type RefObject } from 'react';
import type { ResourceFile } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { FilePath } from '@/components/ui/file-path';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { keepAudioPlace } from './listening';
import { useMediaPosition } from '@/lib/media-session';

/** The <audio> whose track the lock screen shows, if any. */
let sessionOwner: HTMLAudioElement | null = null;

function release(audio: HTMLAudioElement | null) {
  if (!audio || sessionOwner !== audio || !('mediaSession' in navigator)) return;
  sessionOwner = null;
  const session = navigator.mediaSession;
  session.metadata = null;
  session.setActionHandler('previoustrack', null);
  session.setActionHandler('nexttrack', null);
}

type AudioBarProps = {
  /** The one <audio> the music plays in, kept for the whole page: iOS lets an element play only once a tap has started it. */
  audioRef: RefObject<HTMLAudioElement | null>;
  /** The resource's music, in list order. */
  tracks: ResourceFile[];
  /** The id of the one playing, or undefined while closed. */
  playing: number | undefined;
  /** Whether the browser could not play it. */
  failed: boolean;
  onPlay: (f: ResourceFile | undefined) => void;
  onFail: () => void;
  href: (f: ResourceFile) => string;
  /** What the lock screen names the music after, and its picture. */
  album?: Album | undefined;
  /** Whether to keep where a long track was left. */
  keepPlace: boolean;
  /** Whether the listener may save a track the browser cannot play. */
  canDownload: boolean;
};

export type Album = { title: string; cover?: string | undefined };

/**
 * An album played in the page, track after track, in a bar that stays in
 * view while the list scrolls; above the tab bar on a phone, whose lock
 * screen shows the track and skips with its own buttons.
 */
export function AudioBar({
  audioRef,
  tracks,
  playing,
  failed,
  onPlay,
  onFail,
  href,
  album,
  keepPlace,
  canDownload,
}: AudioBarProps) {
  const index = tracks.findIndex((f) => f.id === playing);
  const track = index < 0 ? undefined : tracks[index];
  const previous = index > 0 ? tracks[index - 1] : undefined;
  const next = index >= 0 ? tracks[index + 1] : undefined;

  // Where a long track is, kept every few seconds and when it pauses or ends;
  // play keeps it before the track changes or the bar closes.
  const saved = useRef(0);
  const keep = (audio: HTMLAudioElement, every: number) => {
    if (!keepPlace || Math.abs(audio.currentTime - saved.current) < every) return;
    saved.current = audio.currentTime;
    keepAudioPlace(audio);
  };

  // The track playing was taken out of the resource.
  useEffect(() => {
    if (playing !== undefined && index < 0) onPlay(undefined);
  }, [playing, index, onPlay]);

  // The lock screen shows the bar whose music last started: a page with
  // several (the review page) does not hand it to one that is paused.
  useEffect(() => {
    const audio = audioRef.current;
    if (!track || !audio || !('mediaSession' in navigator)) return;
    const claim = () => {
      sessionOwner = audio;
      const session = navigator.mediaSession;
      session.metadata = new MediaMetadata({
        title: track.name.slice(track.name.lastIndexOf('/') + 1),
        album: album?.title ?? '',
        artwork: album?.cover ? [{ src: album.cover }] : [],
      });
      session.setActionHandler('previoustrack', previous ? () => onPlay(previous) : null);
      session.setActionHandler('nexttrack', next ? () => onPlay(next) : null);
    };
    if (sessionOwner === audio || !audio.paused) claim();
    audio.addEventListener('play', claim);
    return () => audio.removeEventListener('play', claim);
  }, [audioRef, track, previous, next, onPlay, album?.title, album?.cover]);
  useMediaPosition(audioRef);
  // Closed, or gone with its page: the lock screen lets go of it.
  const closed = track === undefined;
  useEffect(() => {
    const audio = audioRef.current;
    if (closed) release(audio);
    return () => release(audio);
  }, [audioRef, closed]);

  return (
    <div
      role="region"
      data-slot="audio-bar"
      aria-label={m.resource_audio_player()}
      hidden={!track}
      className="sticky bottom-4 z-20 flex flex-col gap-2 rounded-2xl border border-border bg-card/95 p-3 shadow-lg backdrop-blur-xl max-md:[body:has([data-slot=mobile-nav])_&]:bottom-[calc(4.25rem+env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:gap-3"
    >
      <div className="flex min-w-0 items-center gap-2 sm:w-64 sm:shrink-0">
        <p className="min-w-0 flex-1 truncate text-[14px] font-medium" title={track?.name}>
          {track && <FilePath name={track.name} />}
        </p>
        {tracks.length > 1 && track && (
          <span className="shrink-0 text-[12px] text-subtle-foreground tabular-nums">
            {m.resource_position({ index: index + 1, count: tracks.length })}
          </span>
        )}
      </div>
      <div className="flex items-center gap-1">
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={!previous}
          onClick={() => previous && onPlay(previous)}
          aria-label={m.resource_audio_previous()}
        >
          <SkipBack />
        </Button>
        {/* Its source is set by whoever starts a track, in the same tap. */}
        <audio
          ref={audioRef}
          controls
          // Chrome and Edge offer a download in the player's menu.
          controlsList={canDownload ? undefined : 'nodownload'}
          onTimeUpdate={(e) => keep(e.currentTarget, 5)}
          onPause={(e) => keep(e.currentTarget, 0)}
          onEnded={(e) => {
            keep(e.currentTarget, 0);
            onPlay(next);
          }}
          // One album at a time where a page lists several (the review page).
          onPlay={(e) => {
            for (const other of document.querySelectorAll('audio')) if (other !== e.currentTarget) other.pause();
          }}
          onError={() => track && onFail()}
          className={cn('h-10 min-w-0 flex-1', failed && 'hidden')}
        />
        {failed && track && (
          <p role="alert" className="flex min-w-0 flex-1 items-center gap-2 text-[13px] text-muted-foreground">
            <span className="min-w-0 flex-1">{m.resource_audio_unplayable()}</span>
            {canDownload && (
              <a href={href(track)} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                <Download />
                {m.resource_download()}
              </a>
            )}
          </p>
        )}
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={!next}
          onClick={() => next && onPlay(next)}
          aria-label={m.resource_audio_next()}
        >
          <SkipForward />
        </Button>
        <Button variant="ghost" size="icon-sm" onClick={() => onPlay(undefined)} aria-label={m.resource_audio_close()}>
          <X />
        </Button>
      </div>
    </div>
  );
}
