import { describe, expect, it } from 'vite-plus/test';
import {
  daysUntil,
  formatBytes,
  formatClock,
  formatDay,
  formatMinutes,
  formatMonth,
  formatWhen,
  upcomingDay,
} from './format';

describe('formatBytes', () => {
  it('picks a readable unit', () => {
    expect(formatBytes(0)).toBe('0\u00a0B');
    expect(formatBytes(1536)).toBe('1.5\u00a0KB');
    expect(formatBytes(20 * 1024 ** 3)).toBe('20.0\u00a0GB');
    expect(formatBytes(3.1 * 1024 ** 4)).toBe('3.1\u00a0TB');
    expect(formatBytes(420 * 1024 ** 3)).toBe('420\u00a0GB');
  });
});

describe('formatWhen', () => {
  const now = new Date(2026, 11, 8, 15, 0);
  it('says today and yesterday', () => {
    expect(formatWhen(new Date(2026, 11, 8, 14, 20).toISOString(), now)).toBe('今天 14:20');
    expect(formatWhen(new Date(2026, 11, 7, 23, 5).toISOString(), now)).toBe('昨天 23:05');
    expect(formatWhen(new Date(2026, 11, 5, 9, 12).toISOString(), now)).toContain('12月5日');
  });
  it('reads a time to come the same way', () => {
    expect(formatWhen(new Date(2026, 11, 8, 18, 0).toISOString(), now)).toBe('今天 18:00');
    expect(formatWhen(new Date(2026, 11, 12, 9, 0).toISOString(), now)).toContain('12月12日');
  });
});

describe('formatDay', () => {
  const now = new Date(2026, 11, 8, 15, 0);
  it('names the day, with its year only when not this one', () => {
    expect(formatDay(new Date(2026, 11, 8, 0, 5).toISOString(), now)).toBe('今天');
    expect(formatDay(new Date(2026, 11, 7, 23, 5).toISOString(), now)).toBe('昨天');
    expect(formatDay(new Date(2026, 11, 5, 9, 12).toISOString(), now)).toBe('12月5日 週六');
    expect(formatDay(new Date(2025, 11, 30, 9, 12).toISOString(), now)).toBe('2025年12月30日 週二');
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

describe('formatClock', () => {
  it('pads seconds, and minutes only after hours', () => {
    expect(formatClock(0)).toBe('0:00');
    expect(formatClock(552.9)).toBe('9:12');
    expect(formatClock(3723)).toBe('1:02:03');
  });
});

describe('formatMinutes', () => {
  it('rounds to minutes', () => {
    expect(formatMinutes(900)).toBe('15 分鐘');
    expect(formatMinutes(20)).toBe('不到 1 分鐘');
  });
});

describe('formatMonth', () => {
  it('reads the year and month', () => {
    expect(formatMonth('2023-09-29')).toBe('2023 年 9 月');
    expect(formatMonth('')).toBe('');
  });
});

describe('upcomingDay', () => {
  const now = new Date(2026, 11, 11, 23, 30);
  it('names a day still to come', () => {
    expect(upcomingDay('2026-12-14', now)).toBe('12月14日');
    expect(upcomingDay('2026-12-12', now)).toBe('12月12日');
  });
  it('says nothing once the day has come, or without a date', () => {
    expect(upcomingDay('2026-12-11', now)).toBe('');
    expect(upcomingDay('2026-10-01', now)).toBe('');
    expect(upcomingDay('', now)).toBe('');
  });
});
