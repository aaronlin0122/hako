import { useEffect, type RefObject } from 'react';

/**
 * Whether the page can put the player itself full screen. An iPhone can
 * only hand the video to its own player, without the page's buttons and
 * subtitles over it: there the player fills the window instead.
 */
export function playerFullscreenAvailable(): boolean {
  const doc = document as Document & { webkitFullscreenEnabled?: boolean };
  return doc.fullscreenEnabled || doc.webkitFullscreenEnabled === true;
}

/** Turns a phone sideways while the player is full screen, where the browser allows it. */
export function useLandscapeFullscreen() {
  useEffect(() => {
    // A phone turns the picture sideways in full screen, as video apps do.
    // Only some browsers allow it (Android yes, iOS no); others stay as held.
    const orientation = screen.orientation as ScreenOrientation & {
      lock?: (o: 'landscape') => Promise<void>;
    };
    const onFullscreen = () => {
      if (!matchMedia('(pointer: coarse)').matches || !orientation?.lock) return;
      if (document.fullscreenElement) orientation.lock('landscape').catch(() => {});
      else orientation.unlock();
    };
    document.addEventListener('fullscreenchange', onFullscreen);
    return () => document.removeEventListener('fullscreenchange', onFullscreen);
  }, []);
}

/** Lets Chrome turn a playing video into picture-in-picture when the viewer leaves the tab. */
export function useAutoPictureInPicture(videoRef: RefObject<HTMLVideoElement | null>) {
  useEffect(() => {
    // Chrome turns a playing video into picture-in-picture by itself when
    // the viewer switches tab or app, for a page that handles this action.
    // Other browsers do not know it and throw: they keep their own ways.
    if (!('mediaSession' in navigator)) return;
    const action = 'enterpictureinpicture' as MediaSessionAction;
    try {
      navigator.mediaSession.setActionHandler(action, () => {
        videoRef.current?.requestPictureInPicture().catch(() => {
          // Refused (no video data yet, or turned off): it stays in the tab.
        });
      });
    } catch {
      return;
    }
    return () => navigator.mediaSession.setActionHandler(action, null);
  }, [videoRef]);
}
