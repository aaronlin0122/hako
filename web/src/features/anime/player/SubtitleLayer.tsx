import JASSUB from 'jassub';
import fallbackFont from '@expo-google-fonts/noto-sans-tc/500Medium/NotoSansTC_500Medium.ttf?url';
import { useEffect, type RefObject } from 'react';

type SubtitleLayerProps = {
  video: RefObject<HTMLVideoElement | null>;
  episodeId: number;
  /** Subtitle track id, or null for none. */
  track: string | null;
  /** File names of the fonts attached to the video. */
  fonts: readonly string[];
};

/**
 * Draws ASS subtitles over the video with libass (WebAssembly), keeping
 * their styles and effects. Noto Sans TC always loads with the fonts attached
 * to the video: libass falls back to it for a font that is missing, and for
 * characters a font lacks, such as Chinese in a Latin-only font.
 */
export function SubtitleLayer({ video, episodeId, track, fonts }: SubtitleLayerProps) {
  useEffect(() => {
    const el = video.current;
    if (!el || !track) return;
    const base = `/api/anime/episodes/${episodeId}`;
    const renderer = new JASSUB({
      video: el,
      subUrl: `${base}/subtitles/${encodeURIComponent(track)}`,
      fonts: [new URL(fallbackFont, location.href).href, ...fonts.map((f) => `${base}/fonts/${encodeURIComponent(f)}`)],
      // libass matches the font's legacy family name (name ID 1), which for
      // this weight carries the weight in it.
      defaultFont: 'Noto Sans TC Medium',
      queryFonts: false,
    });
    return () => {
      void renderer.destroy();
    };
  }, [video, episodeId, track, fonts]);
  return null;
}
