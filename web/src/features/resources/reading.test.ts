import { beforeEach, describe, expect, test } from 'vite-plus/test';
import { keepReadingPlace, keepTextSize, readingPlace, textSize } from './reading';

beforeEach(() => {
  const store = new Map<string, string>();
  globalThis.localStorage = {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
  } as Storage;
});

describe('reading places', () => {
  test('keeps where a file was left, and in how many parts', () => {
    expect(readingPlace('/a')).toBeUndefined();
    keepReadingPlace('/a', { char: 400, parts: 1 });
    keepReadingPlace('/b', { char: 10, parts: 1 });
    keepReadingPlace('/a', { char: 2_000_000, parts: 3 });
    expect(readingPlace('/a')).toEqual({ char: 2_000_000, parts: 3 });
    expect(readingPlace('/b')).toEqual({ char: 10, parts: 1 });
  });

  test('forgets a file given no place', () => {
    keepReadingPlace('/a', { char: 400, parts: 1 });
    keepReadingPlace('/a', undefined);
    expect(readingPlace('/a')).toBeUndefined();
  });

  test('keeps the latest fifty', () => {
    for (let i = 0; i < 60; i++) keepReadingPlace(`/${i}`, { char: 5, parts: 1 });
    expect(readingPlace('/9')).toBeUndefined();
    expect(readingPlace('/10')?.char).toBe(5);
    expect(readingPlace('/59')?.char).toBe(5);
  });

  test('passes over places it cannot read', () => {
    localStorage.setItem('hako.reading', '[["/old",0.3],["/half",0.2,1],["/bad",4,0],["/ok",4,1]]');
    expect(readingPlace('/old')).toBeUndefined();
    expect(readingPlace('/half')).toBeUndefined();
    expect(readingPlace('/bad')).toBeUndefined();
    expect(readingPlace('/ok')).toEqual({ char: 4, parts: 1 });
    localStorage.setItem('hako.reading', '{"x":1}');
    expect(readingPlace('/a')).toBeUndefined();
  });
});

describe('textSize', () => {
  test('is the usual size until another is kept', () => {
    expect(textSize()).toBe(14);
    keepTextSize(18);
    expect(textSize()).toBe(18);
    keepTextSize(14);
    expect(localStorage.getItem('hako.text-size')).toBeNull();
  });

  test('ignores a size it does not offer', () => {
    localStorage.setItem('hako.text-size', '99');
    expect(textSize()).toBe(14);
  });
});
