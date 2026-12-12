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

/** Text pasted from elsewhere with its line ends made plain, its lines trimmed and runs of blank lines cut to one. */
export function tidyLines(s: string): string {
  return s
    .replace(/\r\n?/g, '\n')
    .replace(/[ \t　]+$/gm, '')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}
