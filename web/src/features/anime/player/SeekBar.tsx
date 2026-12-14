import { cn } from 'cn';
import { Slider, TimeSlider } from '@videojs/react';
import { formatClock } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { within, type Span } from './span';

type SeekBarProps = {
  duration: number;
  opening?: Span;
  ending?: Span;
  /** Whether the episode has frames to show at the pointer. */
  storyboard: boolean;
};

/** The time slider, marked where the opening and the ending begin and end. */
export function SeekBar({ duration, opening, ending, storyboard }: SeekBarProps) {
  const marks = [opening?.start, opening?.end, ending?.start, ending?.end].filter(
    (t): t is number => t !== undefined && t > 0 && t < duration,
  );
  return (
    <TimeSlider.Root className="group/slider relative flex h-4 cursor-pointer items-center pointer-coarse:h-7">
      <TimeSlider.Track className="relative h-1 w-full overflow-hidden rounded-full bg-on-scrim/20 transition-[height] group-hover/slider:h-1.5 pointer-coarse:h-1.5">
        <TimeSlider.Buffer className="absolute inset-y-0 left-0 w-(--media-slider-buffer) bg-on-scrim/30" />
        <TimeSlider.Fill className="absolute inset-y-0 left-0 w-(--media-slider-fill) bg-player-accent" />
        {/* Breaks at the ends of the opening and the ending, as between chapters. */}
        {marks.map((t) => (
          <span
            key={t}
            className="absolute inset-y-0 w-0.5 -translate-x-1/2 bg-scrim"
            style={{ left: `${(t / duration) * 100}%` }}
          />
        ))}
      </TimeSlider.Track>
      <TimeSlider.Thumb className="absolute left-(--media-slider-fill) size-3 -translate-x-1/2 rounded-full bg-player-accent opacity-0 group-hover/slider:opacity-100 pointer-coarse:opacity-100" />
      {/* What is at the pointer: the frame, when there is a storyboard, over its time. Held
          half its width from each end so the player does not clip it. */}
      <div
        className={cn(
          'pointer-events-none absolute bottom-6 hidden -translate-x-1/2 flex-col items-center gap-1 group-hover/slider:flex group-data-pointing/slider:flex',
          storyboard
            ? 'left-[clamp(5rem,var(--media-slider-pointer),calc(100%_-_5rem))] md:left-[clamp(6.5rem,var(--media-slider-pointer),calc(100%_-_6.5rem))]'
            : 'left-[clamp(1.75rem,var(--media-slider-pointer),calc(100%_-_1.75rem))]',
        )}
      >
        {storyboard && (
          <Slider.Thumbnail.Root className="max-w-40 overflow-hidden rounded border border-on-scrim/20 md:max-w-52">
            <Slider.Thumbnail.Image />
          </Slider.Thumbnail.Root>
        )}
        <TimeSlider.Value
          type="pointer"
          format={(t) =>
            within(opening, t)
              ? [formatClock(t), m.player_opening()].join(m.common_title_separator())
              : within(ending, t)
                ? [formatClock(t), m.player_ending()].join(m.common_title_separator())
                : formatClock(t)
          }
          className="rounded bg-scrim/80 px-1.5 py-0.5 text-[12px] text-player-fg tabular-nums"
        />
      </div>
    </TimeSlider.Root>
  );
}
