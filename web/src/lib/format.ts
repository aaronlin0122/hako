import { m } from '@/paraglide/messages';
import { getLocale } from '@/paraglide/runtime';

const units = ['B', 'KB', 'MB', 'GB', 'TB'] as const;

/** 1536 → "1.5 KB". Uses 1024-based units, as Windows Explorer does. */
export function formatBytes(bytes: number): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  // A no-break space: "18.7" and "GB" never part at the end of a line.
  return `${value.toFixed(digits)}\u00a0${units[unit]}`;
}

const percentFmt = new Intl.NumberFormat(getLocale(), { style: 'percent', maximumFractionDigits: 0 });

/** 0.125 → "13%": how far through something, in whole percents. */
export function formatPercent(fraction: number): string {
  return percentFmt.format(fraction);
}

const dateFmt = new Intl.DateTimeFormat(getLocale(), { month: 'long', day: 'numeric' });
const dateTimeFmt = new Intl.DateTimeFormat(getLocale(), {
  month: 'long',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
});

/** "12月8日" */
export function formatDate(iso: string): string {
  return dateFmt.format(new Date(iso));
}

/** "今天 14:20", "昨天 23:05", or "12月7日 09:12"; a time to come reads the same way. */
export function formatWhen(iso: string, now = new Date()): string {
  const d = new Date(iso);
  const time = formatTime(iso);
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const day = 24 * 60 * 60 * 1000;
  const t = d.getTime();
  if (t >= startOfToday + day) return dateTimeFmt.format(d);
  if (t >= startOfToday) return m.format_today({ time });
  if (t >= startOfToday - day) return m.format_yesterday({ time });
  return dateTimeFmt.format(d);
}

const weekdayFmt = new Intl.DateTimeFormat(getLocale(), { weekday: 'short' });
const yearDateFmt = new Intl.DateTimeFormat(getLocale(), { year: 'numeric', month: 'long', day: 'numeric' });

/** The day alone, as a heading over that day's lines: "今天", "昨天", "12月7日 週一", or with its year when not this one. */
export function formatDay(iso: string, now = new Date()): string {
  const d = new Date(iso);
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  if (d.getTime() >= startOfToday) return m.format_day_today();
  if (d.getTime() >= startOfToday - 24 * 60 * 60 * 1000) return m.format_day_yesterday();
  const date = (d.getFullYear() === now.getFullYear() ? dateFmt : yearDateFmt).format(d);
  return `${date} ${weekdayFmt.format(d)}`;
}

/** The time of day alone: "07:58". */
export function formatTime(iso: string): string {
  return new Date(iso).toLocaleTimeString(getLocale(), { hour: '2-digit', minute: '2-digit', hour12: false });
}

/** Days from now until iso, rounded up; 0 if already past. */
export function daysUntil(iso: string, now = new Date()): number {
  return Math.max(0, Math.ceil((new Date(iso).getTime() - now.getTime()) / (24 * 60 * 60 * 1000)));
}

/** 552 → "9:12", 3723 → "1:02:03": as the player's own clock reads. */
export function formatClock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const min = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(min).padStart(2, '0')}:${ss}` : `${min}:${ss}`;
}

/** 6 → "第 6 集", 12.5 → "第 12.5 集". */
export function formatEpisode(n: number): string {
  return m.format_episode({ number: n });
}

/** 900 → "15 分鐘", 30 → "不到 1 分鐘". */
export function formatMinutes(seconds: number): string {
  const minutes = Math.round(seconds / 60);
  return minutes < 1 ? m.format_under_a_minute() : m.format_minutes({ minutes });
}

/** "2026-12-14" → "12月14日" while that day is still to come; "" once it has come or when unknown. */
export function upcomingDay(isoDate: string, now = new Date()): string {
  const ymd = /^(\d{4})-(\d{2})-(\d{2})$/.exec(isoDate);
  if (!ymd) return '';
  const day = new Date(Number(ymd[1]), Number(ymd[2]) - 1, Number(ymd[3]));
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  return day > today ? dateFmt.format(day) : '';
}

/** "2023-09-29" → "2023 年 9 月"; "" when the date is unknown. */
export function formatMonth(isoDate: string): string {
  const ym = /^(\d{4})-(\d{2})/.exec(isoDate);
  return ym ? m.format_month({ year: ym[1]!, month: Number(ym[2]) }) : '';
}
