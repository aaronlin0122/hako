import type { AudioTrack, SubtitleTrack } from '@/api/client';
import { m } from '@/paraglide/messages';
import { getLocale } from '@/paraglide/runtime';

const languageNames = new Intl.DisplayNames([getLocale()], { type: 'language' });

function languageName(code: string): string {
  if (!code) return '';
  try {
    return languageNames.of(code) ?? '';
  } catch {
    return '';
  }
}

/** A track's title with its language, or whichever of them it has. */
function named(title: string, language: string): string {
  const lang = languageName(language);
  if (title && lang && !title.includes(lang)) return m.track_title_language({ title, language: lang });
  return title || lang;
}

export function audioLabel(t: AudioTrack): string {
  return named(t.title, t.language) || m.track_audio({ number: t.number });
}

export function subtitleLabel(t: SubtitleTrack): string {
  if (t.converted) return m.track_converted({ name: subtitleLabel({ ...t, script: 'simplified', converted: false }) });
  if (t.id.startsWith('f')) {
    if (t.script === 'traditional') return m.track_file_traditional();
    if (t.script === 'simplified') return m.track_file_simplified();
    return t.number > 1 ? m.track_file_number({ number: t.number }) : m.track_file();
  }
  return named(t.title, t.language) || m.track_embedded({ number: t.number });
}
