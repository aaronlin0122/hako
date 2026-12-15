import { useEffect, type RefObject } from 'react';
import type { Span } from './span';

// Most TV anime open with a 90-second song; 85 seconds lands just after it
// on most shows without eating the first line. Used when the file has no
// chapter for the opening.
export const SKIP_OPENING = 85;

// How far around a known opening or ending the skip still means that song:
// pressed as it begins, or just after it ended (the player may have jumped
// past it on its own a moment before).
const NEAR_SPAN = 10;

/**
 * Where a skip from `time` lands: near a known span (the opening or
 * ending), its end and never further; elsewhere SKIP_OPENING on.
 */
export function skipTarget(span: Span | undefined, time: number, duration: number): number {
  if (span && time >= span.start - NEAR_SPAN && time < span.end + NEAR_SPAN) return Math.max(time, span.end);
  return Math.min(time + SKIP_OPENING, duration || Infinity);
}

/** Jumps as skipTarget says. */
export function skipPast(video: HTMLVideoElement | null, span: Span | undefined) {
  if (video) video.currentTime = skipTarget(span, video.currentTime, video.duration);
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

/** The player's own keys: S, N and P, and Space on a clicked button. Space, arrows and F are otherwise Video.js's. */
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

  useEffect(() => {
    // Space on a button of the player that a click left focused, or that a
    // menu picked with the pointer handed focus back to, pauses, as it does
    // anywhere else on it: Video.js leaves Space to a focused button, which
    // would skip the opening again or open the menu again. A button reached
    // with the keyboard keeps Space, as a button does.
    let pointing = false;
    const onPointer = () => {
      pointing = true;
    };
    const clicked = (e: KeyboardEvent) =>
      pointing &&
      e.key === ' ' &&
      e.target instanceof HTMLButtonElement &&
      e.target.closest('[data-player]') !== null &&
      e.target.closest('[role="menu"]') === null;
    // Kept from the button, which presses itself, and from Video.js's own Space.
    const onSpace = (e: KeyboardEvent) => {
      if (e.key !== ' ') pointing = false;
      if (!clicked(e)) return;
      e.preventDefault();
      e.stopPropagation();
      const v = videoRef.current;
      if (!v || e.repeat) return;
      if (v.paused) void v.play();
      else v.pause();
    };
    const onSpaceUp = (e: KeyboardEvent) => {
      if (!clicked(e)) return;
      e.preventDefault();
      e.stopPropagation();
    };
    document.addEventListener('pointerdown', onPointer, true);
    document.addEventListener('keydown', onSpace, true);
    document.addEventListener('keyup', onSpaceUp, true);
    return () => {
      document.removeEventListener('pointerdown', onPointer, true);
      document.removeEventListener('keydown', onSpace, true);
      document.removeEventListener('keyup', onSpaceUp, true);
    };
  }, [videoRef]);
}
