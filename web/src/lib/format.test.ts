import { describe, expect, it } from 'vite-plus/test';
import { daysUntil, formatBytes, formatWhen } from './format';

describe('formatBytes', () => {
  it('picks a readable unit', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(1536)).toBe('1.5 KB');
    expect(formatBytes(20 * 1024 ** 3)).toBe('20.0 GB');
    expect(formatBytes(3.1 * 1024 ** 4)).toBe('3.1 TB');
    expect(formatBytes(420 * 1024 ** 3)).toBe('420 GB');
  });
});

describe('formatWhen', () => {
  const now = new Date(2026, 11, 8, 15, 0);
  it('says today and yesterday', () => {
    expect(formatWhen(new Date(2026, 11, 8, 14, 20).toISOString(), now)).toBe('今天 14:20');
    expect(formatWhen(new Date(2026, 11, 7, 23, 5).toISOString(), now)).toBe('昨天 23:05');
    expect(formatWhen(new Date(2026, 11, 5, 9, 12).toISOString(), now)).toContain('12月5日');
  });
});

describe('daysUntil', () => {
  const now = new Date(2026, 11, 8, 12, 0);
  it('rounds up and never goes negative', () => {
    expect(daysUntil(new Date(2026, 11, 15, 12, 0).toISOString(), now)).toBe(7);
    expect(daysUntil(new Date(2026, 11, 8, 13, 0).toISOString(), now)).toBe(1);
    expect(daysUntil(new Date(2026, 11, 1).toISOString(), now)).toBe(0);
  });
});
