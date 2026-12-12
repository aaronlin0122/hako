import { SkipBack, SkipForward, X } from 'lucide-react';
import { useEffect } from 'react';
import type { ResourceFile } from '@/api/client';
import { Button } from '@/components/ui/button';
import { FilePath } from '@/components/ui/file-path';
import { m } from '@/paraglide/messages';

type AudioBarProps = {
  /** The resource's music, in list order. */
  tracks: ResourceFile[];
  /** The id of the one playing, or undefined while closed. */
  playing: number | undefined;
  onPlay: (id: number | undefined) => void;
  href: (f: ResourceFile) => string;
};

/**
 * An album played in the page, track after track, in a bar that stays in
 * view while the list scrolls; above the tab bar on a phone, whose lock
 * screen shows the track and skips with its own buttons.
 */
export function AudioBar({ tracks, playing, onPlay, href }: AudioBarProps) {
  const index = tracks.findIndex((f) => f.id === playing);
  const track = index < 0 ? undefined : tracks[index];
  const previous = index > 0 ? tracks[index - 1] : undefined;
  const next = index >= 0 ? tracks[index + 1] : undefined;
  const src = track && `${href(track)}?view=page`;

  useEffect(() => {
    if (!track || !('mediaSession' in navigator)) return;
    const session = navigator.mediaSession;
    session.metadata = new MediaMetadata({ title: track.name.slice(track.name.lastIndexOf('/') + 1) });
    session.setActionHandler('previoustrack', previous ? () => onPlay(previous.id) : null);
    session.setActionHandler('nexttrack', next ? () => onPlay(next.id) : null);
    return () => {
      session.metadata = null;
      session.setActionHandler('previoustrack', null);
      session.setActionHandler('nexttrack', null);
    };
  }, [track, previous, next, onPlay]);

  if (!track) return null;
  return (
    <div
      role="region"
      aria-label={m.resource_audio_player()}
      className="sticky bottom-4 z-20 flex flex-col gap-2 rounded-2xl border border-border bg-card/95 p-3 shadow-lg backdrop-blur-xl max-md:[body:has([data-slot=mobile-nav])_&]:bottom-[calc(4.25rem+env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:gap-3"
    >
      <div className="flex min-w-0 items-center gap-2 sm:w-64 sm:shrink-0">
        <p className="min-w-0 flex-1 truncate text-[14px] font-medium" title={track.name}>
          <FilePath name={track.name} />
        </p>
        {tracks.length > 1 && (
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
          onClick={() => previous && onPlay(previous.id)}
          aria-label={m.resource_audio_previous()}
        >
          <SkipBack />
        </Button>
        {/* key: a new track starts from its beginning, with autoplay. */}
        <audio
          key={track.id}
          src={src}
          controls
          autoPlay
          onEnded={() => onPlay(next?.id)}
          className="h-10 min-w-0 flex-1"
        />
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={!next}
          onClick={() => next && onPlay(next.id)}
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
