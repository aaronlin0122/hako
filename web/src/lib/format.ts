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
