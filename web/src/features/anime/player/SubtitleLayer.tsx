import JASSUB from 'jassub';
import fallbackFont from '@expo-google-fonts/noto-sans-tc/500Medium/NotoSansTC_500Medium.ttf?url';
import { useEffect, useRef, type RefObject } from 'react';

type SubtitleLayerProps = {
  video: RefObject<HTMLVideoElement | null>;
  /** Where the episode's files are. */
  base: string;
  /** Where the fonts attached to its video are. */
  fontBase: string;
  /** Subtitle track id, or null for none. */
  track: string | null;
  /** File names of the fonts attached to the video. */
  fonts: readonly string[];
  /** Seconds to show each line later (negative: earlier), for subtitles out of sync. */
  delay: number;
};

/**
 * Draws ASS subtitles over the video with libass (WebAssembly), keeping
 * their styles and effects. Noto Sans TC always loads with the fonts attached
 * to the video: libass falls back to it for a font that is missing, and for
 * characters a font lacks, such as Chinese in a Latin-only font.
 */
export function SubtitleLayer({ video, base, fontBase, track, fonts, delay }: SubtitleLayerProps) {
  const renderer = useRef<JASSUB>(null);
  // Read when a renderer starts, so a track change keeps the delay.
  const delayNow = useRef(delay);
  delayNow.current = delay;

  // The track is fetched here, not by libass's worker: a worker waiting on
  // a track the server is still taking out of the video could not be
  // stopped, and flipping tracks or episodes would leave one after another
  // running, each with its fonts.
  useEffect(() => {
    const el = video.current;
    if (!el || !track) return;
    const ctl = new AbortController();
    let r: JASSUB | undefined;
    fetch(`${base}/subtitles/${encodeURIComponent(track)}`, { signal: ctl.signal })
      .then((res) => (res.ok ? res.text() : Promise.reject(new Error(String(res.status)))))
      .then((content) => {
        r = new JASSUB({
          video: el,
          timeOffset: -delayNow.current,
          subContent: content,
          fonts: [new URL(fallbackFont, location.href).href, ...fonts.map((f) => `${fontBase}/${f}`)],
          // libass matches the font's legacy family name (name ID 1), which for
          // this weight carries the weight in it.
          defaultFont: 'Noto Sans TC Medium',
          queryFonts: false,
        });
        renderer.current = r;
        // Picked while paused, the track shows on the frame shown.
        if (el.paused && el.readyState > 0) drawPaused(r, el);
      })
      .catch(() => {
        // Gone to another track, or none to be had: nothing to draw.
      });
    return () => {
      ctl.abort();
      renderer.current = null;
      r?.destroy().catch(() => {
        // It failed to start: its worker is stopped all the same.
      });
    };
  }, [video, base, fontBase, track, fonts]);

  // libass draws the line due at video time + offset; over a paused video
  // the change is drawn once by hand.
  useEffect(() => {
    const r = renderer.current;
    if (!r) return;
    r.timeOffset = -delay;
    const v = video.current;
    if (v?.paused) drawPaused(r, v);
  }, [delay, video]);
  return null;
}

/** Draws the line due now over a paused video, which draws no new frames to draw it on. */
function drawPaused(r: JASSUB, v: HTMLVideoElement) {
  r.ready
    .then(() =>
      r.manualRender(
        {
          mediaTime: v.currentTime,
          expectedDisplayTime: performance.now(),
          width: v.videoWidth,
          height: v.videoHeight,
        },
        true,
      ),
    )
    .catch(() => {
      // Destroyed meanwhile: nothing to draw.
    });
}
