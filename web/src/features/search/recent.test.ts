import { beforeEach, describe, expect, test } from 'vite-plus/test';
import { forgetRecentHits, recentHits, rememberHit, type Hit } from './recent';

const work = (id: number): Hit => ({
  kind: 'work',
  id,
  title: `w${id}`,
  sub: '',
  poster: { hasPoster: false, version: 0 },
});

describe('recent search results', () => {
  let store: Map<string, string>;
  beforeEach(() => {
    store = new Map();
    globalThis.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
      removeItem: (k: string) => void store.delete(k),
    } as Storage;
  });

  test('keeps the last five opened, newest first, each once', () => {
    for (const id of [1, 2, 3, 4, 5, 6]) rememberHit(work(id));
    rememberHit(work(4));
    expect(recentHits().map((h) => h.id)).toEqual([4, 6, 5, 3, 2]);
  });

  test('tells a work from a manga or a resource with the same id', () => {
    rememberHit(work(1));
    rememberHit({ kind: 'resource', id: 1, title: 'r1', sub: '' });
    rememberHit({ kind: 'manga', id: 1, title: 'm1', sub: '', cover: { hasCover: true, version: 1, r18: false } });
    expect(recentHits().map((h) => h.kind)).toEqual(['manga', 'resource', 'work']);
  });

  test('are forgotten at logout', () => {
    rememberHit(work(1));
    forgetRecentHits();
    expect(recentHits()).toEqual([]);
  });

  test('ignores what it cannot read', () => {
    store.set('hako.search.recent', '{nope');
    expect(recentHits()).toEqual([]);
    store.set(
      'hako.search.recent',
      JSON.stringify([{ kind: 'work', id: 'x' }, { kind: 'manga', id: 1, title: 'm', sub: '' }, work(2)]),
    );
    expect(recentHits().map((h) => h.id)).toEqual([2]);
    store.set(
      'hako.search.recent',
      JSON.stringify([
        { kind: 'resource', id: 3, title: 'r', sub: '', category: 'games' },
        { kind: 'resource', id: 4, title: 'r', sub: '', category: 'book', cover: '/c' },
        { kind: 'resource', id: 5, title: 'r', sub: '' },
      ]),
    );
    expect(recentHits().map((h) => h.id)).toEqual([4, 5]);
  });
});
