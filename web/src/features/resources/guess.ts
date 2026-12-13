import type { Category } from '@/api/client';

const groups: [Category, string[]][] = [
  ['music', ['mp3', 'flac', 'wav', 'm4a', 'aac', 'ogg', 'opus', 'ape', 'wma', 'alac', 'dsf', 'cue']],
  ['book', ['pdf', 'epub', 'mobi', 'azw3', 'txt', 'doc', 'docx', 'cbz', 'cbr', 'cb7']],
  ['software', ['exe', 'msi', 'msix', 'apk', 'dmg', 'pkg', 'appimage', 'deb', 'rpm', 'jar']],
  [
    'other',
    ['jpg', 'jpeg', 'png', 'gif', 'webp', 'avif', 'bmp', 'mp4', 'mkv', 'avi', 'mov', 'webm', 'm2ts', 'flv', 'wmv'],
  ],
];

type Sized = { name: string; size: number };

/**
 * What picked files suggest a resource is called and what kind it is. The
 * name is the folder they all sit in, or the one file's name without its
 * extension; empty when they share none. The kind is the one most of their
 * bytes are, archives and unknown files aside, and software when nothing says.
 */
export function guessFields(files: readonly Sized[]): { title: string; category: Category } {
  return { title: guessTitle(files), category: guessCategory(files) };
}

function guessTitle(files: readonly Sized[]): string {
  if (files.length === 0) return '';
  const first = files[0]!.name;
  const top = first.split('/')[0]!;
  let title = '';
  if (first.includes('/') && files.every((f) => f.name.startsWith(`${top}/`))) title = top;
  else if (files.length === 1) title = first.slice(first.lastIndexOf('/') + 1).replace(/\.[^.]+$/, '');
  return title.replace(/\s+/g, ' ').trim().slice(0, 100);
}

function guessCategory(files: readonly Sized[]): Category {
  const bytes = new Map<Category, number>();
  for (const f of files) {
    const dot = f.name.lastIndexOf('.');
    if (dot < 0 || dot < f.name.lastIndexOf('/')) continue;
    const ext = f.name.slice(dot + 1).toLowerCase();
    const group = groups.find(([, exts]) => exts.includes(ext));
    // An empty file still counts, a little.
    if (group) bytes.set(group[0], (bytes.get(group[0]) ?? 0) + Math.max(f.size, 1));
  }
  let best: Category = 'software';
  let most = 0;
  for (const [c, n] of bytes) {
    if (n > most) [best, most] = [c, n];
  }
  return best;
}
