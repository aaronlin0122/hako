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
  return `${value.toFixed(digits)} ${units[unit]}`;
}

const dateFmt = new Intl.DateTimeFormat('zh-TW', { month: 'long', day: 'numeric' });
const dateTimeFmt = new Intl.DateTimeFormat('zh-TW', {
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

/** "今天 14:20", "昨天 23:05", or "12月7日 09:12". */
export function formatWhen(iso: string, now = new Date()): string {
  const d = new Date(iso);
  const time = d.toLocaleTimeString('zh-TW', { hour: '2-digit', minute: '2-digit', hour12: false });
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const day = 24 * 60 * 60 * 1000;
  if (d.getTime() >= startOfToday) return `今天 ${time}`;
  if (d.getTime() >= startOfToday - day) return `昨天 ${time}`;
  return dateTimeFmt.format(d);
}

/** Days from now until iso, rounded up; 0 if already past. */
export function daysUntil(iso: string, now = new Date()): number {
  return Math.max(0, Math.ceil((new Date(iso).getTime() - now.getTime()) / (24 * 60 * 60 * 1000)));
}

/** 552 → "09:12", 3723 → "1:02:03". */
export function formatClock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const mm = String(m).padStart(2, '0');
  const ss = String(sec).padStart(2, '0');
  return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
}

/** 6 → "第 6 集", 12.5 → "第 12.5 集". */
export function formatEpisode(n: number): string {
  return `第 ${n} 集`;
}

/** 900 → "15 分鐘", 30 → "不到 1 分鐘". */
export function formatMinutes(seconds: number): string {
  const m = Math.round(seconds / 60);
  return m < 1 ? '不到 1 分鐘' : `${m} 分鐘`;
}

/** "2023-09-29" → "2023 年 9 月"; "" when the date is unknown. */
export function formatMonth(isoDate: string): string {
  const m = /^(\d{4})-(\d{2})/.exec(isoDate);
  return m ? `${m[1]} 年 ${Number(m[2])} 月` : '';
}
