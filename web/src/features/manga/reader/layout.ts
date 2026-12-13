/** How pages are shown: one at a time, two side by side as a printed book opens, or in one long column. */
export type Layout = 'single' | 'double' | 'scroll';
/** Which way pages turn: left to right, or right to left as Japanese manga reads. */
export type Direction = 'rtl' | 'ltr';

type Size = { w: number; h: number };

const wide = (p: Size) => p.w > p.h;

/**
 * Pages grouped as shown at once. Side by side, the first page (the cover)
 * stands alone, then pages pair up; a wide page, already a spread, stands
 * alone, and so does a page whose partner would be one.
 */
export function spreads(pages: Size[], layout: Layout): number[][] {
  if (layout !== 'double') return pages.map((_, i) => [i]);
  const out: number[][] = [];
  let i = 0;
  while (i < pages.length) {
    const next = pages[i + 1];
    if (i === 0 || wide(pages[i]!) || !next || wide(next)) {
      out.push([i]);
      i += 1;
    } else {
      out.push([i, i + 1]);
      i += 2;
    }
  }
  return out;
}

/** The spread a page is in; the last for a page past the end. */
export function spreadOf(groups: number[][], page: number): number {
  const at = groups.findIndex((g) => g.includes(page));
  return at < 0 ? Math.max(0, groups.length - 1) : at;
}

export type Settings = { direction: Direction; layout: Layout | 'auto' };

// Named anew when the default direction became left to right, so a
// direction saved only alongside another setting does not stay.
const KEY = 'hako.manga-reader';
const defaults: Settings = { direction: 'ltr', layout: 'auto' };

/** The reader's settings, kept in this browser. */
export function loadSettings(): Settings {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? '{}');
    if (typeof v !== 'object' || v === null) return defaults;
    const s = v as Partial<Record<keyof Settings, unknown>>;
    return {
      direction: s.direction === 'rtl' ? 'rtl' : 'ltr',
      layout: s.layout === 'single' || s.layout === 'double' || s.layout === 'scroll' ? s.layout : 'auto',
    };
  } catch {
    // Storage can be off (private windows) or hold something else.
    return defaults;
  }
}

export function saveSettings(s: Settings) {
  try {
    localStorage.setItem(KEY, JSON.stringify(s));
  } catch {
    // Nothing to do: the next volume opens at the defaults.
  }
}

/** Which way a key turns the page: 1 forward, -1 back, 0 neither. */
export function keyStep(key: string, direction: Direction): -1 | 0 | 1 {
  switch (key) {
    case 'ArrowLeft':
      return direction === 'rtl' ? 1 : -1;
    case 'ArrowRight':
      return direction === 'rtl' ? -1 : 1;
    case 'ArrowDown':
    case 'PageDown':
    case ' ':
      return 1;
    case 'ArrowUp':
    case 'PageUp':
      return -1;
    default:
      return 0;
  }
}

/** Which way a tap at x, a fraction across the screen, turns the page: the outer thirds turn it, the middle shows the bars. */
export function tapStep(x: number, direction: Direction): -1 | 0 | 1 {
  if (x > 1 / 3 && x < 2 / 3) return 0;
  const left = x <= 1 / 3;
  return left === (direction === 'rtl') ? 1 : -1;
}
