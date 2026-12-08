/** Counts code points, the same way the Go server counts runes in a length limit. */
export function charCount(s: string): number {
  let n = 0;
  for (const _ of s) n++;
  return n;
}

const segmenter = new Intl.Segmenter('zh-TW', { granularity: 'grapheme' });

/** The first visible character of a name, for avatars. Keeps emoji whole. */
export function initial(name: string): string {
  for (const { segment } of segmenter.segment(name)) return segment;
  return '?';
}
