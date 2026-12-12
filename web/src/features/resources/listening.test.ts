import { beforeEach, describe, expect, test } from 'vite-plus/test';
import { keepListeningPlace, listeningPlace } from './listening';

beforeEach(() => {
  const store = new Map<string, string>();
  globalThis.localStorage = {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
  } as Storage;
});

describe('listening places', () => {
  test('keeps where a long track was left', () => {
    keepListeningPlace('/a', 754.6, 3600);
    expect(listeningPlace('/a')).toBe(754);
    keepListeningPlace('/a', 900, 3600);
    expect(listeningPlace('/a')).toBe(900);
  });

  test('forgets short tracks, ones only begun and ones nearly done', () => {
    keepListeningPlace('/song', 120, 240);
    expect(listeningPlace('/song')).toBeUndefined();
    keepListeningPlace('/a', 900, 3600);
    keepListeningPlace('/a', 10, 3600);
    expect(listeningPlace('/a')).toBeUndefined();
    keepListeningPlace('/a', 900, 3600);
    keepListeningPlace('/a', 3570, 3600);
    expect(listeningPlace('/a')).toBeUndefined();
  });

  test('keeps the latest fifty and passes over what it cannot read', () => {
    for (let i = 0; i < 60; i++) keepListeningPlace(`/${i}`, 100, 3600);
    expect(listeningPlace('/9')).toBeUndefined();
    expect(listeningPlace('/59')).toBe(100);
    localStorage.setItem('hako.listening', '[["/x","a"],["/y",-1],["/z",50]]');
    expect(listeningPlace('/x')).toBeUndefined();
    expect(listeningPlace('/y')).toBeUndefined();
    expect(listeningPlace('/z')).toBe(50);
  });
});
