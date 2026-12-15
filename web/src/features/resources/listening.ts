export const LISTENING_KEY = 'hako.listening';
const KEPT = 50;

/** Tracks at least this long, in seconds, carry on where they were left: a drama or a talk, not a song. */
const LONG = 10 * 60;

/** Each long track's place, in seconds, oldest first, kept in this browser. */
type Places = [file: string, seconds: number][];

function places(): Places {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(LISTENING_KEY) ?? '[]');
    return Array.isArray(v)
      ? (v as unknown[]).filter(
          (p): p is Places[number] =>
            Array.isArray(p) && typeof p[0] === 'string' && typeof p[1] === 'number' && p[1] > 0,
        )
      : [];
  } catch {
    // Storage can be off (private windows) or hold something else.
    return [];
  }
}

/** Where listening to file stopped, in seconds, if it was left part way. */
export function listeningPlace(file: string): number | undefined {
  return places().find(([f]) => f === file)?.[1];
}

/**
 * Keeps where listening to file stopped. A short track, one only begun, or
 * one in its last minute is forgotten: it starts from the top next time.
 */
export function keepListeningPlace(file: string, seconds: number, duration: number) {
  const rest = places().filter(([f]) => f !== file);
  const keep = duration >= LONG && seconds >= 30 && duration - seconds > 60;
  const next: Places = keep ? [...rest, [file, Math.floor(seconds)]] : rest;
  try {
    localStorage.setItem(LISTENING_KEY, JSON.stringify(next.slice(-KEPT)));
  } catch {
    // Not kept: the track starts from the top next time.
  }
}

/** Keeps where audio is in its track: every few seconds, and before it stops or moves on. */
export function keepAudioPlace(audio: HTMLAudioElement) {
  if (!audio.currentSrc || !Number.isFinite(audio.duration)) return;
  keepListeningPlace(new URL(audio.currentSrc).pathname, audio.currentTime, audio.duration);
}
