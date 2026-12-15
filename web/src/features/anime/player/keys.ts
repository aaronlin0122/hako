import { useEffect, type RefObject } from 'react';
import { within, type Span } from './span';

// Most TV anime open with a 90-second song; 85 seconds lands just after it
// on most shows without eating the first line. Used when the file has no
// chapter for the opening.
export const SKIP_OPENING = 85;

/** Jumps past the span (the opening or ending) while it plays, otherwise forward by SKIP_OPENING. */
export function skipPast(video: HTMLVideoElement | null, span: Span | undefined) {
  if (!video) return;
  video.currentTime = within(span, video.currentTime)
    ? span!.end
    : Math.min(video.currentTime + SKIP_OPENING, video.duration || Infinity);
}

/** Whether a key press belongs to a field or a shortcut of the browser. */
function typing(e: KeyboardEvent): boolean {
  const t = e.target;
  return (
    e.ctrlKey ||
    e.metaKey ||
    e.altKey ||
    (t instanceof HTMLElement && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)))
  );
}

/** The player's own keys: S, N and P. Space, arrows and F are Video.js's. */
export function usePlayerKeys(
  videoRef: RefObject<HTMLVideoElement | null>,
  opening: Span | undefined,
  onNext: (() => void) | undefined,
  onPrevious: (() => void) | undefined,
) {
  useEffect(() => {
    // S skips the opening, N and P go to the next and previous episode. A
    // held key repeats, and N would then skip episode after episode.
    const onKey = (e: KeyboardEvent) => {
      // A menu or popover that is open handles its own letters.
      if (typing(e) || e.repeat || e.defaultPrevented) return;
      if (e.key === 's' || e.key === 'S') {
        e.preventDefault();
        skipPast(videoRef.current, opening);
      } else if ((e.key === 'n' || e.key === 'N') && onNext) {
        e.preventDefault();
        onNext();
      } else if ((e.key === 'p' || e.key === 'P') && onPrevious) {
        e.preventDefault();
        onPrevious();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [videoRef, opening, onNext, onPrevious]);
}
