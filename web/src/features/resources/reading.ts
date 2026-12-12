const KEY = 'hako.reading';
const KEPT = 50;

/** Where reading a text file stopped: the character at the top, in the text of its first parts parts. */
export type ReadingPlace = { char: number; parts: number };

/** Each text file's place, oldest first, kept in this browser. */
type Places = [file: string, char: number, parts: number][];

const count = (v: unknown, least: number) => Number.isInteger(v) && (v as number) >= least;

function places(): Places {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]');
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
  return p && { char: p[1], parts: p[2] };
}

/** Keeps where reading of file stopped; none, at its start or end, forgets it. */
export function keepReadingPlace(file: string, place: ReadingPlace | undefined) {
  const rest = places().filter(([f]) => f !== file);
  const next: Places = place ? [...rest, [file, place.char, place.parts]] : rest;
  try {
    localStorage.setItem(KEY, JSON.stringify(next.slice(-KEPT)));
  } catch {
    // Not kept: the text still reads from the top.
  }
}

const resourceFile = /^\/api\/resources\/(\d+)\/files\/\d+$/;

/** The resources with a text left part way, by id, the one read last first. */
export function readingResources(): number[] {
  const ids = places()
    .map(([f]) => Number(resourceFile.exec(f)?.[1]))
    .filter((id) => id > 0)
    .reverse();
  return [...new Set(ids)];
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

const PICTURES_KEY = 'hako.pictures';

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
