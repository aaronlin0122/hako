import { describe, expect, test } from 'vite-plus/test';
import { SKIP_OPENING, skipTarget } from './keys';

const opening = { start: 100, end: 190, auto: true };

describe('skipping', () => {
  test('in or just before the opening lands at its end', () => {
    expect(skipTarget(opening, 120, 1440)).toBe(190);
    expect(skipTarget(opening, 189.5, 1440)).toBe(190);
    expect(skipTarget(opening, 95, 1440)).toBe(190);
  });

  test('just after the opening, as after the player skipped it, stays', () => {
    expect(skipTarget(opening, 190.4, 1440)).toBe(190.4);
  });

  test('far from it, or with none known, goes on by the usual length', () => {
    expect(skipTarget(opening, 600, 1440)).toBe(600 + SKIP_OPENING);
    expect(skipTarget(undefined, 30, 1440)).toBe(30 + SKIP_OPENING);
    expect(skipTarget(undefined, 1400, 1440)).toBe(1440);
  });
});
