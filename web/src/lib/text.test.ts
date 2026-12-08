import { describe, expect, test } from 'vite-plus/test';
import { charCount, initial } from './text';

describe('charCount', () => {
  test('counts code points like Go runes', () => {
    expect(charCount('abc')).toBe(3);
    expect(charCount('動漫')).toBe(2);
    expect(charCount('😀')).toBe(1);
  });
});

describe('initial', () => {
  test('takes the first grapheme', () => {
    expect(initial('阿倫')).toBe('阿');
    expect(initial('👨‍👩‍👧 家')).toBe('👨‍👩‍👧');
    expect(initial('')).toBe('?');
  });
});
