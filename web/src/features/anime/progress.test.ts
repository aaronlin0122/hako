import { describe, expect, test } from 'vite-plus/test';
import type { ShelfWork } from '@/api/client';
import { continueLabel, episodeSummary, watchedFraction, watchState } from './progress';
import { seasonLabel } from './season';

const work = (over: Partial<ShelfWork>) =>
  ({ available: 0, total: 0, watched: 0, started: false, ...over }) as ShelfWork;

describe('progress', () => {
  test('counts the episodes of a finished or airing work', () => {
    expect(episodeSummary(work({ available: 12, total: 12 }))).toBe('12 集');
    expect(episodeSummary(work({ available: 3, total: 12 }))).toBe('有 3 集，共 12 集');
    // Bangumi does not always know the total.
    expect(episodeSummary(work({ available: 5, total: 0 }))).toBe('5 集');
  });
  test('says how far into an episode', () => {
    expect(watchedFraction(30, 120)).toBe(0.25);
    expect(watchedFraction(200, 120)).toBe(1);
    expect(watchedFraction(10, 0)).toBe(0);
    expect(continueLabel(6, 0, 1440)).toBe('第 6 集 · 還沒看');
    expect(continueLabel(6, 540, 1440)).toBe('第 6 集 · 剩 15 分鐘');
    // The last seconds still leave a minute to watch.
    expect(continueLabel(6, 1430, 1440)).toBe('第 6 集 · 剩 1 分鐘');
  });
  test('places a work on the watched filter', () => {
    expect(watchState(work({ available: 3 }))).toBe('unwatched');
    expect(watchState(work({ available: 3, watched: 1, started: true }))).toBe('watching');
    expect(watchState(work({ available: 3, watched: 3, started: true }))).toBe('done');
    expect(watchState(work({ available: 0, started: true }))).toBe('watching');
  });
  test('names a broadcast season', () => {
    expect(seasonLabel('2023-10')).toBe('2023 秋季');
    expect(seasonLabel('2024-01')).toBe('2024 冬季');
    expect(seasonLabel('2024-04')).toBe('2024 春季');
    expect(seasonLabel('2024-07')).toBe('2024 夏季');
    expect(seasonLabel('')).toBe('其他');
  });
});
