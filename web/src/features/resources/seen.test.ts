import { beforeEach, describe, expect, test } from 'vite-plus/test';
import { newSince } from './seen';

const storage = () => {
  const store = new Map<string, string>();
  return {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
  } as Storage;
};

describe('newSince', () => {
  beforeEach(() => {
    globalThis.localStorage = storage();
    globalThis.sessionStorage = storage();
  });

  test('marks nothing the first time', () => {
    expect(newSince(1000)).toBeUndefined();
  });

  test('counts from the last session, for the whole of this one', () => {
    newSince(1000);
    newSince(2000);
    globalThis.sessionStorage = storage(); // a new session
    expect(newSince(5000)).toBe(2000);
    expect(newSince(6000)).toBe(2000);
    globalThis.sessionStorage = storage();
    expect(newSince(9000)).toBe(6000);
  });
});
