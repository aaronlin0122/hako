import { useEffect, type RefObject } from 'react';

/** How far the lock screen's and a headset's skip buttons go, in seconds. */
const SKIP_S = 10;

/** The media the lock screen shows: the one that last started. */
let owner: HTMLMediaElement | null = null;

/** Whether el is the media the lock screen shows. */
export function ownsSession(el: HTMLMediaElement | null): boolean {
  return el !== null && owner === el;
}

function setHandler(action: MediaSessionAction, handler: MediaSessionActionHandler | null) {
  try {
    navigator.mediaSession.setActionHandler(action, handler);
  } catch {
    // Not known to this browser.
  }
}

/** The lock screen lets go of what el showed, if el is what it shows. */
export function releaseSession(el: HTMLMediaElement | null) {
  if (!ownsSession(el) || !('mediaSession' in navigator)) return;
  navigator.mediaSession.metadata = null;
  setHandler('previoustrack', null);
  setHandler('nexttrack', null);
}

/**
 * Lets the phone's lock screen, Control Center and a headset follow and
 * move the media playing in el once it starts: where it is and how long it
 * runs, scrubbing to a place, and skipping back and ahead. Playing and
 * pausing the browser already does. element changes when ref comes to hold
 * another element.
 */
export function useMediaPosition(ref: RefObject<HTMLMediaElement | null>, element?: unknown) {
  useEffect(() => {
    const el = ref.current;
    if (!el || !('mediaSession' in navigator)) return;
    const session = navigator.mediaSession;
    const show = () => {
      if (owner !== el || !Number.isFinite(el.duration) || el.duration <= 0) return;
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
    const actions: [MediaSessionAction, MediaSessionActionHandler][] = [
      ['seekto', (d) => d.seekTime !== undefined && to(d.seekTime)],
      ['seekbackward', (d) => to(el.currentTime - (d.seekOffset ?? SKIP_S))],
      ['seekforward', (d) => to(el.currentTime + (d.seekOffset ?? SKIP_S))],
    ];
    const claim = () => {
      owner = el;
      for (const [action, handler] of actions) setHandler(action, handler);
      show();
    };
    if (owner === null || !el.paused) claim();
    el.addEventListener('play', claim);
    // Where it is, as it plays: the lock screen moves on by itself between.
    const events = ['loadedmetadata', 'durationchange', 'ratechange', 'pause', 'seeked'] as const;
    for (const e of events) el.addEventListener(e, show);
    return () => {
      el.removeEventListener('play', claim);
      for (const e of events) el.removeEventListener(e, show);
      if (owner !== el) return;
      releaseSession(el);
      for (const [action] of actions) setHandler(action, null);
      owner = null;
    };
  }, [ref, element]);
}
