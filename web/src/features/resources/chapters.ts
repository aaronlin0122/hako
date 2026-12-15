/** A chapter heading in a text file: its title, and where it starts (a string index). */
export type Chapter = { title: string; at: number };

const NUMBER = '[0-9０-９零〇一二兩两三四五六七八九十百千萬万]+';
const UNIT = '[章回節节卷集篇部話话幕]';
const NAMED = '序章|序言|序|楔子|引子|前言|尾聲|尾声|終章|终章|後記|后记|番外';
const SPACE = '[ \\t\\u3000]*';
/** A short line that opens with 第N章 (回, 卷, …) or names a part such as 序章 or 後記. */
const HEADING = new RegExp(
  `^${SPACE}((?:第${NUMBER}${UNIT}|${NAMED}|Chapter ${NUMBER})(?:[ \\t\\u3000:：.、]|$)[^\\n]{0,40}?)${SPACE}$`,
  'gmu',
);

/** The headings found in parts read lately: a long novel's are not looked for again as each new part comes. */
const found = new Map<string, Chapter[]>();
const FOUND_KEPT = 128;

function headingsIn(text: string): Chapter[] {
  let list = found.get(text);
  if (!list) {
    list = [];
    for (const match of text.matchAll(HEADING)) {
      list.push({ title: match[1]!, at: match.index + match[0].indexOf(match[1]!) });
    }
    if (found.size >= FOUND_KEPT) found.clear();
    found.set(text, list);
  }
  return list;
}

/**
 * The chapter headings of a novel read in parts, each ending at a line
 * break, in order, with where they start in all the parts together. Text
 * with fewer than three is not taken for chaptered.
 */
export function chapters(parts: readonly string[]): Chapter[] {
  const all: Chapter[] = [];
  let offset = 0;
  for (const part of parts) {
    for (const h of headingsIn(part)) all.push({ title: h.title, at: h.at + offset });
    offset += part.length;
  }
  return all.length >= 3 ? all : [];
}
