const KEY = 'hako.reading';
const KEPT = 50;

/** How far into each text file it was read, 0 to 1, oldest first, kept in this browser. */
type Places = [file: string, at: number][];

function places(): Places {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]');
    return Array.isArray(v)
      ? (v as unknown[]).filter(
          (p): p is [string, number] => Array.isArray(p) && typeof p[0] === 'string' && typeof p[1] === 'number',
        )
      : [];
  } catch {
    // Storage can be off (private windows) or hold something else.
    return [];
  }
}

/** Where reading of file stopped, 0 when it was not read or was read to the end. */
export function readingPlace(file: string): number {
  return places().find(([f]) => f === file)?.[1] ?? 0;
}

/** Keeps how far file has been read; the start or the end forgets it. */
export function keepReadingPlace(file: string, at: number) {
  const rest = places().filter(([f]) => f !== file);
  const next: Places = at > 0.002 && at < 0.995 ? [...rest, [file, at]] : rest;
  try {
    localStorage.setItem(KEY, JSON.stringify(next.slice(-KEPT)));
  } catch {
    // Not kept: the text still reads from the top.
  }
}
