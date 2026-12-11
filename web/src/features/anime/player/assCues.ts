/** A line of dialogue as plain text, for the browser's own subtitle display. */
export type PlainCue = { start: number; end: number; text: string };

// Lines placed or drawn on the picture are signs and effects, not dialogue;
// without their styles they would only crowd the lines that are.
const sign = /\\(?:pos|move|org|clip|iclip|p[1-9])\b/;

function seconds(time: string): number {
  const [h, m, s] = time.trim().split(':');
  return Number(h) * 3600 + Number(m) * 60 + Number(s);
}

/**
 * The dialogue of an ASS script as plain text, in order of time: styles,
 * signs and effects dropped, for picture-in-picture and the iPhone's full
 * screen, which show only the browser's own subtitles. A line drawn in
 * several layers comes out once.
 */
export function assCues(script: string): PlainCue[] {
  const cues: PlainCue[] = [];
  const seen = new Set<string>();
  let inEvents = false;
  let fields: string[] = [];
  for (const raw of script.split(/\r?\n/)) {
    const line = raw.trim();
    if (line.startsWith('[')) {
      inEvents = line.toLowerCase() === '[events]';
      continue;
    }
    if (!inEvents) continue;
    if (line.startsWith('Format:')) {
      fields = line
        .slice('Format:'.length)
        .split(',')
        .map((f) => f.trim().toLowerCase());
      continue;
    }
    if (!line.startsWith('Dialogue:') || fields.length === 0) continue;
    const parts = line.slice('Dialogue:'.length).split(',');
    // Text is the last field and may hold commas of its own.
    const values = [...parts.slice(0, fields.length - 1), parts.slice(fields.length - 1).join(',')];
    const field = (name: string) => values[fields.indexOf(name)] ?? '';
    const rawText = field('text');
    if (sign.test(rawText)) continue;
    const text = rawText
      .replace(/\{[^}]*\}/g, '')
      .replace(/\\[Nn]/g, '\n')
      .replace(/\\h/g, ' ')
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean)
      .join('\n');
    const start = seconds(field('start'));
    const end = seconds(field('end'));
    if (!text || !(end > start)) continue;
    const key = `${start}|${end}|${text}`;
    if (seen.has(key)) continue;
    seen.add(key);
    cues.push({ start, end, text });
  }
  return cues.sort((a, b) => a.start - b.start);
}
