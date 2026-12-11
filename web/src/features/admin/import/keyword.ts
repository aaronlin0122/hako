/**
 * A Bangumi search keyword from a release's folder or file path: its last
 * part, without the extension and the [group], 【…】 and (1080p) style tags.
 */
export function keywordFromPath(path: string): string {
  const name = path.slice(Math.max(path.lastIndexOf('\\'), path.lastIndexOf('/')) + 1);
  return name
    .replace(/\.(mkv|mp4|avi|webm|m4v|mov|ts)$/i, '')
    .replace(/\[[^\]]*\]|【[^】]*】|\((?:\d{3,4}p|bd|web|hevc|x26[45])[^)]*\)/gi, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}
