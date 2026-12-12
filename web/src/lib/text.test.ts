import { describe, expect, test } from 'vite-plus/test';
import { charCount, initial, linkParts, tidyLines } from './text';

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

describe('linkParts', () => {
  test('finds web addresses among the text', () => {
    expect(linkParts('官網：https://example.com/a?b=1，載點在 http://x.org/。')).toEqual([
      { text: '官網：' },
      { text: 'https://example.com/a?b=1', href: 'https://example.com/a?b=1' },
      { text: '，載點在 ' },
      { text: 'http://x.org/', href: 'http://x.org/' },
      { text: '。' },
    ]);
  });

  test('leaves a closing full stop or bracket out of the address', () => {
    expect(linkParts('(see https://example.com/x).')).toEqual([
      { text: '(see ' },
      { text: 'https://example.com/x', href: 'https://example.com/x' },
      { text: ').' },
    ]);
  });

  test('links nothing but http and https', () => {
    expect(linkParts('javascript:alert(1) ftp://x file:///c')).toEqual([
      { text: 'javascript:alert(1) ftp://x file:///c' },
    ]);
    expect(linkParts('')).toEqual([]);
  });
});
