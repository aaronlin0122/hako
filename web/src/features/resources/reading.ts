const KEY = 'hako.reading';
const KEPT = 50;

/** Where reading a text file stopped: at, 0 to 1, of its first parts parts. */
export type ReadingPlace = { at: number; parts: number };

/** Each text file's place, oldest first, kept in this browser. */
type Places = [file: string, at: number, parts?: number][];

function places(): Places {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]');
    return Array.isArray(v)
      ? (v as unknown[]).filter(
          (p): p is Places[number] =>
            Array.isArray(p) &&
            typeof p[0] === 'string' &&
            typeof p[1] === 'number' &&
            (p[2] === undefined || (Number.isInteger(p[2]) && (p[2] as number) >= 1)),
        )
      : [];
  } catch {
    // Storage can be off (private windows) or hold something else.
    return [];
  }
}

/** Where reading of file stopped; the top of its first part when it was not read or was read to the end. */
export function readingPlace(file: string): ReadingPlace {
  const p = places().find(([f]) => f === file);
  return { at: p?.[1] ?? 0, parts: p?.[2] ?? 1 };
}

/**
 * Keeps how far file has been read, at of the parts shown; the top of the
 * first part forgets it, and so does the end when whole says the end of the
 * file is shown.
 */
export function keepReadingPlace(file: string, { at, parts }: ReadingPlace, whole: boolean) {
  const rest = places().filter(([f]) => f !== file);
  const forget = (at <= 0.002 && parts === 1) || (at >= 0.995 && whole);
  const next: Places = forget ? rest : [...rest, [file, at, parts]];
  try {
    localStorage.setItem(KEY, JSON.stringify(next.slice(-KEPT)));
  } catch {
    // Not kept: the text still reads from the top.
  }
}
