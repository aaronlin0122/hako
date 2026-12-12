import { File, FileArchive, FileImage, FileMusic, FileText, FileVideo } from 'lucide-react';
import { describe, expect, test } from 'vite-plus/test';
import { fileIcon } from './fileKind';

describe('fileIcon', () => {
  test('picks the icon by extension, any case', () => {
    expect(fileIcon('cover.JPG')).toBe(FileImage);
    expect(fileIcon('ep01.mkv')).toBe(FileVideo);
    expect(fileIcon('OST/01.flac')).toBe(FileMusic);
    expect(fileIcon('setup.7z')).toBe(FileArchive);
    expect(fileIcon('book.epub')).toBe(FileText);
  });

  test('falls back to a plain file', () => {
    expect(fileIcon('setup.exe')).toBe(File);
    expect(fileIcon('README')).toBe(File);
    expect(fileIcon('v1.2/README')).toBe(File);
  });
});
