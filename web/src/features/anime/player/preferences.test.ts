import { beforeEach, describe, expect, it } from 'vite-plus/test';
import type { AudioTrack, SubtitleTrack } from '@/api/client';
import {
  autoSkipOpening,
  preferredAudio,
  preferredSubtitle,
  saveAudio,
  saveAutoSkip,
  saveSubtitle,
} from './preferences';

const track = (id: string, script: SubtitleTrack['script'], isDefault = false): SubtitleTrack => ({
  id,
  number: 1,
  title: '',
  language: '',
  script,
  default: isDefault,
});

const traditional = track('f0', 'traditional', true);
const simplified = track('f1', 'simplified');
const embedded = track('s2', '');
const tracks = [traditional, simplified, embedded];

describe('subtitle preference', () => {
  beforeEach(() => {
    const store = new Map<string, string>();
    globalThis.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    } as Storage;
  });

  it('starts with the default until the viewer chooses', () => {
    expect(preferredSubtitle(tracks)).toBe('f0');
  });

  it('keeps the script chosen last', () => {
    saveSubtitle(simplified);
    expect(preferredSubtitle(tracks)).toBe('f1');
    // An episode without that script falls back to its default.
    expect(preferredSubtitle([traditional])).toBe('f0');
  });

  it('keeps subtitles off', () => {
    saveSubtitle(null);
    expect(preferredSubtitle(tracks)).toBeNull();
  });

  it('ignores a choice without a script', () => {
    saveSubtitle(simplified);
    saveSubtitle(embedded);
    expect(preferredSubtitle(tracks)).toBe('f1');
  });

  it('keeps skipping openings apart from the subtitle', () => {
    expect(autoSkipOpening()).toBe(false);
    saveSubtitle(simplified);
    saveAutoSkip(true);
    expect(autoSkipOpening()).toBe(true);
    expect(preferredSubtitle(tracks)).toBe('f1');
  });
});

const audio = (index: number, language: string): AudioTrack => ({ index, number: index + 1, title: '', language });

describe('audio preference', () => {
  beforeEach(() => {
    const store = new Map<string, string>();
    globalThis.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    } as Storage;
  });

  const ja = audio(1, 'ja');
  const zh = audio(2, 'zh');

  it('starts with the default until the viewer chooses', () => {
    expect(preferredAudio([ja, zh], 1)).toBe(1);
  });

  it('keeps the language chosen last', () => {
    saveAudio(zh);
    expect(preferredAudio([audio(0, 'ja'), audio(3, 'zh')], 0)).toBe(3);
    // An episode without that language falls back to its default.
    expect(preferredAudio([ja], 1)).toBe(1);
  });

  it('ignores a track without a language', () => {
    saveAudio(zh);
    saveAudio(audio(4, ''));
    expect(preferredAudio([ja, zh], 1)).toBe(2);
  });
});
