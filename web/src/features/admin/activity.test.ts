import { describe, expect, test } from 'vite-plus/test';
import type { components } from '@/api/schema.gen';
import { collapse } from './activity';

type Entry = components['schemas']['ActivityEntry'];

let id = 100;
const entry = (at: string, over: Partial<Entry> = {}): Entry => ({
  id: id--,
  at,
  action: 'login',
  actor: 'Mika',
  userId: 2,
  origin: 'lan',
  ip: '192.168.1.5',
  subject: '',
  detail: {},
  ...over,
});

describe('collapse', () => {
  test('folds the same thing done again within the hour', () => {
    const runs = collapse([
      entry('2026-12-12T08:50:00Z'),
      entry('2026-12-12T08:20:00Z'),
      entry('2026-12-12T07:55:00Z'),
      // An hour and more after the newest of the run starts a new line.
      entry('2026-12-12T07:40:00Z'),
    ]);
    expect(runs.map((r) => [r.count, r.since])).toEqual([
      [3, '2026-12-12T07:55:00Z'],
      [1, '2026-12-12T07:40:00Z'],
    ]);
  });

  test('keeps apart what differs in who, what, where or about what', () => {
    const at = '2026-12-12T08:00:00Z';
    const runs = collapse([
      entry(at),
      entry(at, { ip: '100.64.0.1', origin: 'tailscale' }),
      entry(at, { userId: 3, actor: 'Ren' }),
      entry(at, { action: 'watch', subject: 'Frieren', detail: { episode: '1' } }),
      entry(at, { action: 'watch', subject: 'Frieren', detail: { episode: '2' } }),
      entry(at, { action: 'watch', subject: 'Frieren', detail: { episode: '2' } }),
    ]);
    expect(runs.map((r) => r.count)).toEqual([1, 1, 1, 1, 2]);
  });
});
