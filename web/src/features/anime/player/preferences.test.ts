import { beforeEach, describe, expect, it } from 'vite-plus/test';
import type { SubtitleTrack } from '@/api/client';
import { autoSkipOpening, preferredSubtitle, saveAutoSkip, saveSubtitle } from './preferences';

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
