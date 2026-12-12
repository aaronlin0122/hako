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

// A web address runs to a space or to the punctuation Chinese text puts
// after it; a full stop, comma or bracket at its end closes the sentence.
const webAddress = /https?:\/\/[^\s<>"'，。、；：！？）」』】》]+/g;
const trailing = /[.,;:!?)\]}]+$/;

/** Text cut into plain runs and web addresses, so the addresses can be links. */
export function linkParts(s: string): { text: string; href?: string }[] {
  const parts: { text: string; href?: string }[] = [];
  let at = 0;
  for (const match of s.matchAll(webAddress)) {
    const href = match[0].replace(trailing, '');
    if (match.index > at) parts.push({ text: s.slice(at, match.index) });
    parts.push({ text: href, href });
    at = match.index + href.length;
  }
  if (at < s.length) parts.push({ text: s.slice(at) });
  return parts;
}
