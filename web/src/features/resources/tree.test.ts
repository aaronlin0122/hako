import { describe, expect, it } from 'vite-plus/test';
import { baseName, fileTree } from './tree';

const f = (name: string, size = 1) => ({ name, size });

describe('fileTree', () => {
  it('keeps files at the top as they are', () => {
    const t = fileTree([f('a.txt'), f('b.txt')]);
    expect(t.files.map((x) => x.name)).toEqual(['a.txt', 'b.txt']);
    expect(t.folders).toEqual([]);
    expect(t.count).toBe(2);
  });
  it('shows a chain of single folders as one', () => {
    const t = fileTree([f('OST/flac/01.flac', 2), f('OST/flac/02.flac', 3)]);
    expect(t.folders).toHaveLength(1);
    const d = t.folders[0]!;
    expect(d.name).toBe('OST/flac');
    expect(d.path).toBe('OST/flac/');
    expect(d.files.map((x) => baseName(x.name))).toEqual(['01.flac', '02.flac']);
    expect([d.count, d.size]).toEqual([2, 5]);
  });
  it('keeps folders apart where they branch', () => {
    const t = fileTree([f('OST/flac/01.flac'), f('OST/mp3/01.mp3'), f('OST/cover.jpg'), f('readme.txt')]);
    const ost = t.folders[0]!;
    expect(ost.name).toBe('OST');
    expect(ost.files.map((x) => x.name)).toEqual(['OST/cover.jpg']);
    expect(ost.folders.map((d) => [d.name, d.path, d.count])).toEqual([
      ['flac', 'OST/flac/', 1],
      ['mp3', 'OST/mp3/', 1],
    ]);
    expect(t.files.map((x) => x.name)).toEqual(['readme.txt']);
    expect(t.count).toBe(4);
  });
});
