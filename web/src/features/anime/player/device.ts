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

type WebKitVideo = HTMLVideoElement & { webkitEnterFullscreen?: () => void; webkitPresentationMode?: string };

/** Whether the browser, not the page, is drawing the video: picture-in-picture or the iPhone's own player. */
export function presentedByBrowser(v: HTMLVideoElement): boolean {
  const mode = (v as WebKitVideo).webkitPresentationMode;
  return document.pictureInPictureElement === v || mode === 'picture-in-picture' || mode === 'fullscreen';
}

/**
 * Whether the video can also be handed to the iPhone's own full-screen
 * player, for those who prefer it to the page's: offered only where the
 * page cannot go full screen itself.
 */
export function systemPlayerAvailable(): boolean {
  return !playerFullscreenAvailable() && 'webkitEnterFullscreen' in HTMLVideoElement.prototype;
}

/** Hands the video to the iPhone's own full-screen player. */
export function enterSystemPlayer(video: HTMLVideoElement | null) {
  (video as WebKitVideo | null)?.webkitEnterFullscreen?.();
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

/**
 * Lets a playing video go on in picture-in-picture when the viewer leaves
 * the tab or app, where the browser does that by itself: Chrome, and
 * Safari for a video in the iPhone's own player. element changes when
 * videoRef comes to hold another video.
 */
export function useAutoPictureInPicture(videoRef: RefObject<HTMLVideoElement | null>, element: unknown) {
  // Safari's word for it, on the element.
  useEffect(() => {
    videoRef.current?.setAttribute('autopictureinpicture', '');
  }, [videoRef, element]);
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
