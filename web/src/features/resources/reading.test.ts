import { beforeEach, describe, expect, test } from 'vite-plus/test';
import { keepReadingPlace, readingPlace } from './reading';

const top = { at: 0, parts: 1 };

describe('reading places', () => {
  beforeEach(() => {
    const store = new Map<string, string>();
    globalThis.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    } as Storage;
  });

  test('keeps where a file was left, and how many parts were read', () => {
    expect(readingPlace('/a')).toEqual(top);
    keepReadingPlace('/a', { at: 0.4, parts: 1 }, false);
    keepReadingPlace('/b', { at: 0.1, parts: 1 }, true);
    keepReadingPlace('/a', { at: 0.5, parts: 3 }, false);
    expect(readingPlace('/a')).toEqual({ at: 0.5, parts: 3 });
    expect(readingPlace('/b')).toEqual({ at: 0.1, parts: 1 });
  });

  test('forgets a file read to its end or back at the top', () => {
    keepReadingPlace('/a', { at: 0.4, parts: 1 }, true);
    keepReadingPlace('/a', { at: 1, parts: 1 }, true);
    expect(readingPlace('/a')).toEqual(top);
    keepReadingPlace('/b', { at: 0.4, parts: 1 }, false);
    keepReadingPlace('/b', { at: 0, parts: 1 }, false);
    expect(readingPlace('/b')).toEqual(top);
  });

  test('keeps the end of a part that has more after it, and the top of a later part', () => {
    keepReadingPlace('/a', { at: 1, parts: 2 }, false);
    expect(readingPlace('/a')).toEqual({ at: 1, parts: 2 });
    keepReadingPlace('/a', { at: 0, parts: 2 }, false);
    expect(readingPlace('/a')).toEqual({ at: 0, parts: 2 });
  });

  test('keeps the latest fifty', () => {
    for (let i = 0; i < 60; i++) keepReadingPlace(`/${i}`, { at: 0.5, parts: 1 }, true);
    expect(readingPlace('/9')).toEqual(top);
    expect(readingPlace('/10').at).toBe(0.5);
    expect(readingPlace('/59').at).toBe(0.5);
  });

  test('reads places kept before parts, and survives storage holding something else', () => {
    localStorage.setItem('hako.reading', '[["/old",0.3],["/bad",0.2,0]]');
    expect(readingPlace('/old')).toEqual({ at: 0.3, parts: 1 });
    expect(readingPlace('/bad')).toEqual(top);
    localStorage.setItem('hako.reading', '{"x":1}');
    expect(readingPlace('/a')).toEqual(top);
  });
});
