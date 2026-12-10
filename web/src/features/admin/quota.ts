/** Upload quotas the admin picks from, in bytes; 0 is no limit. */
export const GB = 1024 ** 3;
export const quotaOptions = [
  { value: 5 * GB, label: '5 GB' },
  { value: 20 * GB, label: '20 GB' },
  { value: 50 * GB, label: '50 GB' },
  { value: 0, label: '不限' },
] as const;
