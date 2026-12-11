// A word of a release tag, not of a title: an episode number, resolution,
// source, codec or subtitle language.
const tagWord =
  /^(\d{1,4}(v\d)?|\d{1,4}-\d{1,4}|\d{3,4}p|\d+x\d+|(web|bd|tv|dvd)(rip|-?dl)?|baha|cr|nf|amzn|b-global|bilibili|hevc|avc|x26[45]|h\.?26[45]|aac|flac|opus|ma10p|1?0bit|8bit|mp4|mkv|chs|cht|jpsc|jptc|gb|big5|.*(字幕|内封|內封|简|繁|日).*)$/i;

const isTag = (s: string) => s.split(/[\s_+&]+/).every((w) => tagWord.test(w));

/**
 * A Bangumi search keyword from a release's folder or file path: its last
 * part, without the extension, the episode number and the [group], 【…】 and
 * (1080p) style tags. Where the title itself is in brackets, as in
 * [Group][Title][01][1080p], it is the longest bracket that is not a tag.
 */
export function keywordFromPath(path: string): string {
  const name = path
    .slice(Math.max(path.lastIndexOf('\\'), path.lastIndexOf('/')) + 1)
    .replace(/\.(mkv|mp4|avi|webm|m4v|mov|ts)$/i, '');
  const bare = withoutEpisode(
    name
      .replace(/\[[^\]]*\]|【[^】]*】|\((?:\d{3,4}p|bd|web|hevc|x26[45])[^)]*\)/gi, ' ')
      .replace(/\s+/g, ' ')
      .trim(),
  );
  if (bare) return bare;

  const inBrackets = [...name.matchAll(/\[([^\]]*)\]|【([^】]*)】/g)]
    .map((b) => (b[1] ?? b[2] ?? '').trim())
    .filter((b) => b && !isTag(b));
  // The first of several is the group that made the release.
  const titles = inBrackets.length > 1 ? inBrackets.slice(1) : inBrackets;
  return withoutEpisode(titles.reduce((a, b) => (b.length > a.length ? b : a), ''));
}

/** Drops a trailing episode number: " - 01", "第01話", "EP01", "S01E01". */
function withoutEpisode(s: string): string {
  return s
    .replace(/\s*-\s*\d{1,4}(v\d)?(\s*end)?$/i, '')
    .replace(/\s*第\s*\d{1,4}\s*[話话集]$/, '')
    .replace(/\s*(S\d{1,2})?E(P)?\d{1,4}$/i, '')
    .trim();
}
