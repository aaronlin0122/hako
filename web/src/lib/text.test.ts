import { describe, expect, test } from 'vite-plus/test';
import { charCount, initial, tidyLines } from './text';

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

describe('tidyLines', () => {
  test('keeps one blank line between paragraphs', () => {
    expect(tidyLines('一。\r\n\r\n\r\n\r\n[简介原文]\r\nここ。 \r\n')).toBe('一。\n\n[简介原文]\nここ。');
    expect(tidyLines('a\n \n　\nb')).toBe('a\n\nb');
  });
});
