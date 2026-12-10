import type { Category } from '@/api/client';

export const categories: readonly { value: Category; label: string }[] = [
  { value: 'software', label: '軟體' },
  { value: 'book', label: '電子書' },
  { value: 'music', label: '音樂' },
  { value: 'other', label: '其他' },
];

export function categoryLabel(c: Category): string {
  return categories.find((x) => x.value === c)?.label ?? '';
}
