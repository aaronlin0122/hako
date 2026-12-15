export const READING_KEY = 'hako.reading';
const KEPT = 50;

/**
 * Where reading a text file stopped: the character at the top, in the text
 * of its first parts parts, and about how far through the file that is (0–1).
 */
export type ReadingPlace = { char: number; parts: number; through?: number | undefined };

/** Each text file's place, oldest first, kept in this browser. */
type Places = [file: string, char: number, parts: number, through?: number][];

const count = (v: unknown, least: number) => Number.isInteger(v) && (v as number) >= least;
const fraction = (v: unknown) => (typeof v === 'number' && v >= 0 && v <= 1 ? v : undefined);

function places(): Places {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(READING_KEY) ?? '[]');
    return Array.isArray(v)
      ? (v as unknown[]).filter(
          (p): p is Places[number] => Array.isArray(p) && typeof p[0] === 'string' && count(p[1], 0) && count(p[2], 1),
        )
      : [];
  } catch {
    // Storage can be off (private windows) or hold something else.
    return [];
  }
}

/** Where reading of file stopped, if it was left part way. */
export function readingPlace(file: string): ReadingPlace | undefined {
  const p = places().find(([f]) => f === file);
  return p && { char: p[1], parts: p[2], through: fraction(p[3]) };
}

/** How far through each of files reading stopped, for those left part way and measured. */
export function readThrough(files: string[]): Map<string, number> {
  const through = new Map<string, number>();
  for (const [f, , , far] of places()) {
    const v = fraction(far);
    if (v !== undefined && files.includes(f)) through.set(f, v);
  }
  return through;
}

/** Which of files was left part way last, if any. */
export function lastRead(files: string[]): string | undefined {
  return places().findLast(([f]) => files.includes(f))?.[0];
}

/** Keeps where reading of file stopped; none, at its start or end, forgets it. */
export function keepReadingPlace(file: string, place: ReadingPlace | undefined) {
  const rest = places().filter(([f]) => f !== file);
  const kept: Places[number] | undefined =
    place &&
    (place.through === undefined
      ? [file, place.char, place.parts]
      : [file, place.char, place.parts, Math.round(place.through * 1000) / 1000]);
  const next: Places = kept ? [...rest, kept] : rest;
  try {
    localStorage.setItem(READING_KEY, JSON.stringify(next.slice(-KEPT)));
  } catch {
    // Not kept: the text still reads from the top.
  }
}

const resourceFile = /^\/api\/resources\/(\d+)\/files\/(\d+)$/;

/** A resource with a text left part way: which, and how far through it is. */
export type Reading = { id: number; file: number; through: number | undefined };

export const HIDDEN_KEY = 'hako.reading-hidden';

/** Places taken out of continue reading, as file and character: reading on moves the place, and brings it back. */
function hiddenPlaces(): [file: string, char: number][] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(HIDDEN_KEY) ?? '[]');
    return Array.isArray(v)
      ? (v as unknown[]).filter(
          (h): h is [string, number] => Array.isArray(h) && typeof h[0] === 'string' && count(h[1], 0),
        )
      : [];
  } catch {
    return [];
  }
}

/** The resources with a text left part way, the one read last first. */
export function readingResources(): Reading[] {
  const seen = new Set<number>();
  const found: Reading[] = [];
  const hidden = hiddenPlaces();
  for (const [f, char, , through] of places().reverse()) {
    const m = resourceFile.exec(f);
    const id = Number(m?.[1]);
    if (!m || seen.has(id)) continue;
    seen.add(id);
    if (hidden.some(([hf, hc]) => hf === f && hc === char)) continue;
    found.push({ id, file: Number(m[2]), through: fraction(through) });
  }
  return found;
}

/** Takes a resource out of continue reading, keeping where it was left, until it is read on. */
export function hideReading(id: number) {
  const ofIt = places().filter(([f]) => Number(resourceFile.exec(f)?.[1]) === id);
  const rest = hiddenPlaces().filter(([f]) => !ofIt.some(([g]) => g === f));
  try {
    localStorage.setItem(HIDDEN_KEY, JSON.stringify([...rest, ...ofIt.map(([f, char]) => [f, char])].slice(-KEPT)));
  } catch {
    // Not kept: it stays in the row.
  }
}

const SIZE_KEY = 'hako.text-size';
/** The sizes reading text comes in, in pixels. */
export const TEXT_SIZES = [13, 14, 16, 18, 20, 22];
const DEFAULT_SIZE = 14;

/** The size the reader chose for reading text, in this browser. */
export function textSize(): number {
  try {
    const v = Number(localStorage.getItem(SIZE_KEY));
    return TEXT_SIZES.includes(v) ? v : DEFAULT_SIZE;
  } catch {
    return DEFAULT_SIZE;
  }
}

/** Keeps the size chosen for reading text. */
export function keepTextSize(px: number) {
  try {
    if (px === DEFAULT_SIZE) localStorage.removeItem(SIZE_KEY);
    else localStorage.setItem(SIZE_KEY, String(px));
  } catch {
    // Not kept: the next text opens at the usual size.
  }
}

export const PICTURES_KEY = 'hako.pictures';

/** The picture last looked at in each picture book, by file id, oldest first. */
function seenPictures(): number[] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(PICTURES_KEY) ?? '[]');
    return Array.isArray(v) ? (v as unknown[]).filter((id): id is number => count(id, 1)) : [];
  } catch {
    return [];
  }
}

/** Which of a book's pictures, by id, was looked at last, if it was left part way. */
export function picturePlace(book: number[]): number | undefined {
  return seenPictures().findLast((id) => book.includes(id));
}

/**
 * Keeps the picture looked at in a book of pictures. Its first one, where
 * the book opens anyway, and its last one, the book read through, forget it.
 */
export function keepPicturePlace(book: number[], id: number) {
  const rest = seenPictures().filter((p) => !book.includes(p));
  const next = id === book[0] || id === book.at(-1) ? rest : [...rest, id];
  try {
    localStorage.setItem(PICTURES_KEY, JSON.stringify(next.slice(-KEPT)));
  } catch {
    // Not kept: the book opens at its first picture.
  }
}
