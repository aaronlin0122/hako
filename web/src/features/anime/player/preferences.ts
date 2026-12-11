/** Volume, mute and speed, kept in this browser so the next episode starts the same way. */
type Preferences = { volume: number; muted: boolean; rate: number };

const KEY = 'hako.player';

function load(): Partial<Preferences> {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? '{}');
    return typeof v === 'object' && v !== null ? (v as Partial<Preferences>) : {};
  } catch {
    // Storage can be off (private windows) or hold something else.
    return {};
  }
}

/** Puts the saved volume, mute and speed on a video that has just loaded. */
export function applyPreferences(video: HTMLVideoElement) {
  const p = load();
  if (typeof p.volume === 'number' && p.volume >= 0 && p.volume <= 1) video.volume = p.volume;
  if (typeof p.muted === 'boolean') video.muted = p.muted;
  if (typeof p.rate === 'number' && p.rate >= 0.25 && p.rate <= 4) video.playbackRate = p.rate;
}

/** Saves the video's volume, mute and speed after the viewer changes them. */
export function savePreferences(video: HTMLVideoElement) {
  try {
    localStorage.setItem(
      KEY,
      JSON.stringify({ volume: video.volume, muted: video.muted, rate: video.playbackRate } satisfies Preferences),
    );
  } catch {
    // Nothing to do: the next episode starts at the defaults.
  }
}
