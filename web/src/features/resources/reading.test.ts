import { beforeEach, describe, expect, test } from 'vite-plus/test';
import { keepReadingPlace, readingPlace } from './reading';

describe('reading places', () => {
  beforeEach(() => {
    const store = new Map<string, string>();
    globalThis.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    } as Storage;
  });

  test('keeps where a file was left', () => {
    expect(readingPlace('/a')).toBe(0);
    keepReadingPlace('/a', 0.4);
    keepReadingPlace('/b', 0.1);
    keepReadingPlace('/a', 0.5);
    expect(readingPlace('/a')).toBe(0.5);
    expect(readingPlace('/b')).toBe(0.1);
  });

  test('forgets a file read to the end or back at the top', () => {
    keepReadingPlace('/a', 0.4);
    keepReadingPlace('/a', 1);
    expect(readingPlace('/a')).toBe(0);
    keepReadingPlace('/b', 0.4);
    keepReadingPlace('/b', 0);
    expect(readingPlace('/b')).toBe(0);
  });

  test('keeps the latest fifty', () => {
    for (let i = 0; i < 60; i++) keepReadingPlace(`/${i}`, 0.5);
    expect(readingPlace('/9')).toBe(0);
    expect(readingPlace('/10')).toBe(0.5);
    expect(readingPlace('/59')).toBe(0.5);
  });

  test('survives storage holding something else', () => {
    localStorage.setItem('hako.reading', '{"x":1}');
    expect(readingPlace('/a')).toBe(0);
    keepReadingPlace('/a', 0.3);
    expect(readingPlace('/a')).toBe(0.3);
  });
});
