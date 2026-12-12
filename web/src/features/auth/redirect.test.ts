import { describe, expect, test } from 'vite-plus/test';
import { safeRedirect } from './redirect';

describe('safeRedirect', () => {
  test('keeps a path on this site', () => {
    expect(safeRedirect('/watch/1/2?t=95')).toBe('/watch/1/2?t=95');
    expect(safeRedirect('/')).toBe('/');
  });
  test('sends anything that could leave the site home', () => {
    for (const target of [
      undefined,
      '',
      'https://evil.example',
      '//evil.example',
      '/\\evil.example',
      'javascript:alert(1)',
    ]) {
      expect(safeRedirect(target)).toBe('/');
    }
  });
});
