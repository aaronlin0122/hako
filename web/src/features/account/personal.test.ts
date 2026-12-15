import { beforeEach, describe, expect, test } from 'vite-plus/test';
import { forgetPersonal, keepPersonalFor } from './personal';

const stub = () => {
  const store = new Map<string, string>();
  return {
    store,
    storage: {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
      removeItem: (k: string) => void store.delete(k),
    } as Storage,
  };
};

describe('what a browser keeps of a person', () => {
  let local: Map<string, string>;
  let session: Map<string, string>;
  beforeEach(() => {
    const l = stub();
    const s = stub();
    local = l.store;
    session = s.store;
    globalThis.localStorage = l.storage;
    globalThis.sessionStorage = s.storage;
    local.set('hako.search.recent', '[]');
    local.set('hako.reading', '[]');
    local.set('hako.listening', '[]');
    local.set('hako.theme', 'dark');
    session.set('hako.resources.since', '1');
  });

  test('stays for the same person and goes for another', () => {
    keepPersonalFor(1);
    expect(local.has('hako.reading')).toBe(false);
    local.set('hako.reading', '[]');
    keepPersonalFor(1);
    expect(local.has('hako.reading')).toBe(true);
    keepPersonalFor(2);
    expect(local.has('hako.reading')).toBe(false);
    expect(local.has('hako.search.recent')).toBe(false);
    expect(local.get('hako.theme')).toBe('dark');
  });

  test('goes at logout, settings of the device stay', () => {
    forgetPersonal();
    expect([...local.keys()]).toEqual(['hako.theme']);
    expect(session.size).toBe(0);
  });
});
