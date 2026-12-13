import { useEffect, useRef, useState, type RefObject } from 'react';
import { assCues, type PlainCue } from './assCues';

type NativeSubtitlesProps = {
  video: RefObject<HTMLVideoElement | null>;
  /** Where the episode's files are. */
  base: string;
  /** Subtitle track id, or null for none. */
  track: string | null;
  /** Its name in the browser's own subtitle menu. */
  label: string;
  /** Seconds to show each line later (negative: earlier). */
  delay: number;
};

type WebKitVideo = HTMLVideoElement & { webkitPresentationMode?: string };

/** Whether the browser, not the page, is drawing the video: picture-in-picture or the iPhone's own player. */
function presentedByBrowser(v: WebKitVideo): boolean {
  return (
    document.pictureInPictureElement === v ||
    v.webkitPresentationMode === 'picture-in-picture' ||
    v.webkitPresentationMode === 'fullscreen'
  );
}

/**
 * The subtitles' dialogue as the browser's own text track, shown only where
 * the page's subtitle layer cannot be: picture-in-picture and the iPhone's
 * own full-screen player carry the video alone. Plain text, without the styles.
 */
export function NativeSubtitles({ video, base, track, label, delay }: NativeSubtitlesProps) {
  const [cues, setCues] = useState<PlainCue[]>([]);
  const textTrack = useRef<TextTrack>(null);

  useEffect(() => {
    setCues([]);
    if (!track) return;
    const ctl = new AbortController();
    fetch(`${base}/subtitles/${encodeURIComponent(track)}`, { signal: ctl.signal })
      .then((r) => (r.ok ? r.text() : ''))
      .then((text) => setCues(assCues(text)))
      .catch(() => {
        // Gone or cancelled: the page's own layer still shows them.
      });
    return () => ctl.abort();
  }, [base, track]);

  useEffect(() => {
    const v = video.current as WebKitVideo | null;
    // No track until there is something to show: the iPhone lists each one.
    if (!v || (cues.length === 0 && !textTrack.current)) return;
    // A track added by script cannot be removed, so the one is reused.
    const t = (textTrack.current ??= v.addTextTrack('subtitles', label, 'zh'));
    t.mode = 'hidden';
    for (const c of Array.from(t.cues ?? [])) t.removeCue(c);
    for (const c of cues) t.addCue(new VTTCue(c.start + delay, c.end + delay, c.text));
    const sync = () => {
      t.mode = cues.length > 0 && presentedByBrowser(v) ? 'showing' : 'hidden';
    };
    sync();
    const events = ['enterpictureinpicture', 'leavepictureinpicture', 'webkitpresentationmodechanged'];
    for (const e of events) v.addEventListener(e, sync);
    return () => {
      for (const e of events) v.removeEventListener(e, sync);
    };
  }, [video, cues, delay, label]);

  return null;
}
