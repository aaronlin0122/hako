import { describe, expect, it } from 'vite-plus/test';
import { guessFields } from './guess';

const f = (name: string, size = 100) => ({ name, size });

describe('guessFields', () => {
  it('names a picked folder after it, and an album as music', () => {
    expect(
      guessFields([
        f('OST Soundtrack/flac/01.flac', 9000),
        f('OST Soundtrack/flac/02.flac'),
        f('OST Soundtrack/cover.jpg'),
      ]),
    ).toEqual({ title: 'OST Soundtrack', category: 'music' });
  });
  it('names one file without its extension', () => {
    expect(guessFields([f('Setup_v1.2.exe')])).toEqual({ title: 'Setup_v1.2', category: 'software' });
    expect(guessFields([f('小說 第一卷.epub')])).toEqual({ title: '小說 第一卷', category: 'book' });
  });
  it('leaves the name empty for loose files, and takes the kind most bytes are', () => {
    expect(guessFields([f('a.jpg', 500), f('b.png', 500), f('c.pdf', 10)])).toEqual({ title: '', category: 'other' });
  });
  it('says software when only archives or unknown files were picked', () => {
    expect(guessFields([f('pack.zip'), f('data.bin')]).category).toBe('software');
  });
});
