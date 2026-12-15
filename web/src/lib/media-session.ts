import { useEffect, type RefObject } from 'react';

/** How far the lock screen's and a headset's skip buttons go, in seconds. */
const SKIP_S = 10;

/**
 * Lets the phone's lock screen, Control Center and a headset follow and
 * move the media playing in el: where it is and how long it runs, scrubbing
 * to a place, and skipping back and ahead. Playing and pausing the browser
 * already does. element changes when ref comes to hold another element.
 */
export function useMediaPosition(ref: RefObject<HTMLMediaElement | null>, element?: unknown) {
  useEffect(() => {
    const el = ref.current;
    if (!el || !('mediaSession' in navigator)) return;
    const session = navigator.mediaSession;
    const show = () => {
      if (!Number.isFinite(el.duration) || el.duration <= 0) return;
      try {
        session.setPositionState({
          duration: el.duration,
          playbackRate: el.playbackRate || 1,
          position: Math.min(el.currentTime, el.duration),
        });
      } catch {
        // A browser that takes no position: its lock screen shows none.
      }
    };
    const to = (t: number) => {
      el.currentTime = Math.max(0, Math.min(t, Number.isFinite(el.duration) ? el.duration : t));
      show();
    };
    const handlers: [MediaSessionAction, MediaSessionActionHandler][] = [
      ['seekto', (d) => d.seekTime !== undefined && to(d.seekTime)],
      ['seekbackward', (d) => to(el.currentTime - (d.seekOffset ?? SKIP_S))],
      ['seekforward', (d) => to(el.currentTime + (d.seekOffset ?? SKIP_S))],
    ];
    for (const [action, handler] of handlers) {
      try {
        session.setActionHandler(action, handler);
      } catch {
        // Not known to this browser.
      }
    }
    // Where it is, as it plays: the lock screen moves on by itself between.
    const events = ['loadedmetadata', 'durationchange', 'ratechange', 'play', 'pause', 'seeked'] as const;
    for (const e of events) el.addEventListener(e, show);
    show();
    return () => {
      for (const e of events) el.removeEventListener(e, show);
      for (const [action] of handlers) {
        try {
          session.setActionHandler(action, null);
        } catch {
          // As above.
        }
      }
    };
  }, [ref, element]);
}
