import type { AudioTrack, SubtitleTrack } from '@/api/client';

/**
 * Volume, mute, speed, the kind of subtitle, the audio language and whether to skip openings,
 * kept in this browser so the next episode starts the same way.
 */
type Preferences = {
  volume: number;
  muted: boolean;
  rate: number;
  /** off, or the script of the Chinese subtitle last chosen. */
  subtitle: 'off' | 'traditional' | 'simplified';
  /** Jump past an opening the file's chapters mark, once per episode. */
  autoSkip: boolean;
  /** The language of the audio track last chosen, such as ja. */
  audio: string;
  /**
   * Seconds the subtitles were moved, as [work id, seconds], least recently
   * set first: a release's subtitles are off by the same amount in every
   * episode. Only works with a delay.
   */
  delays: [number, number][];
};

// Works whose subtitle delay is kept; the oldest go first.
const KEPT_DELAYS = 50;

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

function save(change: Partial<Preferences>) {
  try {
    localStorage.setItem(KEY, JSON.stringify({ ...load(), ...change }));
  } catch {
    // Nothing to do: the next episode starts at the defaults.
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
  save({ volume: video.volume, muted: video.muted, rate: video.playbackRate });
}

/**
 * The subtitle to start with: none if the viewer last turned them off, one
 * in the script they last chose, otherwise the server's default. Returns a
 * track id, or null for none.
 */
export function preferredSubtitle(tracks: SubtitleTrack[]): string | null {
  const want = load().subtitle;
  if (want === 'off') return null;
  const match = tracks.find((t) => t.script === want) ?? tracks.find((t) => t.default);
  return match?.id ?? null;
}

/** Remembers the viewer's subtitle choice; one without a script leaves the last. */
export function saveSubtitle(track: SubtitleTrack | null) {
  if (track === null) save({ subtitle: 'off' });
  else if (track.script === 'traditional' || track.script === 'simplified') save({ subtitle: track.script });
}

/** Whether openings are skipped without asking. */
export function autoSkipOpening(): boolean {
  return load().autoSkip === true;
}

export function saveAutoSkip(on: boolean) {
  save({ autoSkip: on });
}

/**
 * The audio track to start with: the first in the language the viewer last
 * chose, otherwise the server's default. Returns a track index.
 */
export function preferredAudio(tracks: AudioTrack[], fallback: number): number {
  const want = load().audio;
  if (!want) return fallback;
  return tracks.find((t) => t.language === want)?.index ?? fallback;
}

/** Remembers the language of the viewer's audio choice; one without a language leaves the last. */
export function saveAudio(track: AudioTrack | undefined) {
  if (track?.language) save({ audio: track.language });
}

/** The subtitle delay last set for a work, in seconds; 0 when none. */
export function subtitleDelay(workId: number): number {
  const delays = load().delays;
  const v = Array.isArray(delays) ? delays.find((d) => Array.isArray(d) && d[0] === workId)?.[1] : undefined;
  return typeof v === 'number' && Number.isFinite(v) && Math.abs(v) <= 60 ? v : 0;
}

/** Remembers a work's subtitle delay for its other episodes. */
export function saveSubtitleDelay(workId: number, seconds: number) {
  const saved = load().delays;
  const delays = (Array.isArray(saved) ? saved : []).filter((d) => Array.isArray(d) && d[0] !== workId);
  if (seconds !== 0) delays.push([workId, seconds]);
  save({ delays: delays.slice(-KEPT_DELAYS) });
}
