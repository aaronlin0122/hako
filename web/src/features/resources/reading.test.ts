import { beforeEach, describe, expect, test } from 'vite-plus/test';
import {
  hideReading,
  keepPicturePlace,
  keepReadingPlace,
  keepTextSize,
  lastRead,
  picturePlace,
  readingPlace,
  readingResources,
  readThrough,
  textSize,
} from './reading';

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

  test('lists the resources left part way, the one read last first', () => {
    keepReadingPlace('/api/resources/3/files/9', { char: 5, parts: 1 });
    keepReadingPlace('/api/s/token/files/4', { char: 5, parts: 1 });
    keepReadingPlace('/api/resources/7/files/20', { char: 5, parts: 1 });
    keepReadingPlace('/api/resources/3/files/10', { char: 5, parts: 1 });
    expect(readingResources()).toEqual([
      { id: 3, file: 10, through: undefined },
      { id: 7, file: 20, through: undefined },
    ]);
  });

  test('hides a resource from continue reading until it is read on', () => {
    keepReadingPlace('/api/resources/3/files/9', { char: 5, parts: 1 });
    keepReadingPlace('/api/resources/7/files/20', { char: 5, parts: 1 });
    hideReading(3);
    expect(readingResources()).toEqual([{ id: 7, file: 20, through: undefined }]);
    expect(readingPlace('/api/resources/3/files/9')).toEqual({ char: 5, parts: 1 });
    keepReadingPlace('/api/resources/3/files/9', { char: 80, parts: 1 });
    expect(readingResources().map((r) => r.id)).toEqual([3, 7]);
  });

  test('keeps how far through a file is', () => {
    keepReadingPlace('/api/resources/3/files/9', { char: 5, parts: 1, through: 0.51234 });
    expect(readingPlace('/api/resources/3/files/9')).toEqual({ char: 5, parts: 1, through: 0.512 });
    expect(readingResources()).toEqual([{ id: 3, file: 9, through: 0.512 }]);
    localStorage.setItem('hako.reading', '[["/api/resources/4/files/1",5,1,7]]');
    expect(readingResources()).toEqual([{ id: 4, file: 1, through: undefined }]);
  });

  test('tells how far through each of some files reading stopped', () => {
    keepReadingPlace('/a', { char: 5, parts: 1, through: 0.25 });
    keepReadingPlace('/b', { char: 5, parts: 1 });
    keepReadingPlace('/c', { char: 5, parts: 1, through: 0.5 });
    expect(readThrough(['/a', '/b', '/d'])).toEqual(new Map([['/a', 0.25]]));
  });

  test('tells which of some files was left part way last', () => {
    keepReadingPlace('/a', { char: 5, parts: 1 });
    keepReadingPlace('/b', { char: 5, parts: 1 });
    keepReadingPlace('/c', { char: 5, parts: 1 });
    expect(lastRead(['/a', '/b'])).toBe('/b');
    expect(lastRead(['/d'])).toBeUndefined();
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

describe('picture places', () => {
  test('keeps the picture looked at in each book', () => {
    expect(picturePlace([1, 2, 3])).toBeUndefined();
    keepPicturePlace([1, 2, 3], 2);
    keepPicturePlace([7, 8, 9], 8);
    expect(picturePlace([1, 2, 3])).toBe(2);
    expect(picturePlace([7, 8, 9])).toBe(8);
  });

  test('forgets a book read to its last picture, or back at its first', () => {
    keepPicturePlace([1, 2, 3], 2);
    keepPicturePlace([1, 2, 3], 3);
    expect(picturePlace([1, 2, 3])).toBeUndefined();
    keepPicturePlace([1, 2, 3], 2);
    keepPicturePlace([1, 2, 3], 1);
    expect(picturePlace([1, 2, 3])).toBeUndefined();
  });

  test('ignores what it cannot read', () => {
    localStorage.setItem('hako.pictures', '[0,"2",3.5,4]');
    expect(picturePlace([2, 4])).toBe(4);
    localStorage.setItem('hako.pictures', 'nope');
    expect(picturePlace([2, 4])).toBeUndefined();
  });
});
