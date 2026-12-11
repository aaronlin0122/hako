import { describe, expect, test } from 'vite-plus/test';
import { hidden } from './upload';

describe('hidden', () => {
  test('finds hidden files and folders anywhere in a path', () => {
    expect(hidden('.DS_Store')).toBe(true);
    expect(hidden('album/.git/config')).toBe(true);
    expect(hidden('album/01 Intro.flac')).toBe(false);
    expect(hidden('v1.2/setup.exe')).toBe(false);
  });
});
