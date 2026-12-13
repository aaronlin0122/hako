import { File, FileArchive, FileImage, FileMusic, FileText, FileVideo, type LucideIcon } from 'lucide-react';

const kinds: [LucideIcon, string[]][] = [
  [FileImage, ['jpg', 'jpeg', 'png', 'gif', 'webp', 'avif', 'bmp', 'heic', 'svg', 'psd']],
  [FileVideo, ['mp4', 'mkv', 'avi', 'mov', 'webm', 'm2ts', 'ts', 'flv', 'wmv']],
  [FileMusic, ['mp3', 'flac', 'wav', 'm4a', 'aac', 'ogg', 'opus', 'ape', 'wma']],
  [FileArchive, ['zip', '7z', 'rar', 'tar', 'gz', 'xz', 'bz2', 'zst', 'iso']],
  [FileText, ['pdf', 'epub', 'mobi', 'azw3', 'txt', 'md', 'doc', 'docx', 'cbz', 'cbr', 'cb7']],
];

/** The icon for a file by its extension; a plain file when it is none of the kinds above. */
export function fileIcon(name: string): LucideIcon {
  const dot = name.lastIndexOf('.');
  if (dot < 0 || dot < name.lastIndexOf('/')) return File;
  const ext = name.slice(dot + 1).toLowerCase();
  return kinds.find(([, exts]) => exts.includes(ext))?.[0] ?? File;
}
