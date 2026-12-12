import { describe, expect, test } from 'vite-plus/test';
import { dropped, hidden, quotaNote } from './upload';

describe('hidden', () => {
  test('finds hidden files and folders anywhere in a path', () => {
    expect(hidden('.DS_Store')).toBe(true);
    expect(hidden('album/.git/config')).toBe(true);
    expect(hidden('album/01 Intro.flac')).toBe(false);
    expect(hidden('v1.2/setup.exe')).toBe(false);
    expect(hidden('album/Thumbs.db')).toBe(true);
    expect(hidden('desktop.ini')).toBe(true);
    expect(hidden('notes/desktop.ini.txt')).toBe(false);
  });
});

type Fake = FileSystemEntry & { children?: Fake[]; broken?: boolean };

function file(fullPath: string, broken = false): Fake {
  const name = fullPath.slice(fullPath.lastIndexOf('/') + 1);
  return {
    name,
    fullPath,
    isFile: true,
    isDirectory: false,
    file: (ok: (f: File) => void, fail: (e: Error) => void) =>
      broken ? fail(new Error('locked')) : ok(new File(['x'], name)),
  } as unknown as Fake;
}

function folder(fullPath: string, children: Fake[], broken = false): Fake {
  return {
    name: fullPath.slice(fullPath.lastIndexOf('/') + 1),
    fullPath,
    isFile: false,
    isDirectory: true,
    createReader: () => {
      // Two at a time, like a browser reading a big folder in batches.
      let at = 0;
      return {
        readEntries: (ok: (batch: Fake[]) => void, fail: (e: Error) => void) => {
          if (broken) return fail(new Error('denied'));
          ok(children.slice(at, at + 2));
          at += 2;
        },
      };
    },
  } as unknown as Fake;
}

function drop(...entries: Fake[]): DataTransfer {
  return { items: entries.map((e) => ({ webkitGetAsEntry: () => e })), files: [] } as unknown as DataTransfer;
}

describe('dropped', () => {
  test('walks folders in batches and keeps their paths', async () => {
    const album = folder('/album', [
      file('/album/01.flac'),
      file('/album/.DS_Store'),
      folder('/album/CD2', [file('/album/CD2/01.flac')]),
      file('/album/cover.jpg'),
      folder('/album/.git', [file('/album/.git/config')]),
    ]);
    const names = (await dropped(drop(album, file('/notes.txt')))).map((p) => p.name);
    expect(names.sort()).toEqual(['album/01.flac', 'album/CD2/01.flac', 'album/cover.jpg', 'notes.txt']);
  });

  test('skips what cannot be read and keeps the rest', async () => {
    const album = folder('/album', [
      file('/album/ok.txt'),
      file('/album/locked.txt', true),
      folder('/album/sub', [], true),
    ]);
    const names = (await dropped(drop(album))).map((p) => p.name);
    expect(names).toEqual(['album/ok.txt']);
  });
});

describe('quotaNote', () => {
  const quota = { quotaBytes: 100, usedBytes: 60 };
  test('no quota, or one of 0, says nothing', () => {
    expect(quotaNote(undefined, [{ name: 'a', size: 1000 }], [])).toBeUndefined();
    expect(quotaNote({ quotaBytes: 0, usedBytes: 500 }, [{ name: 'a', size: 1000 }], [])).toBeUndefined();
  });
  test('files that fit say nothing', () => {
    expect(
      quotaNote(
        quota,
        [
          { name: 'a', size: 25 },
          { name: 'b', size: 15 },
        ],
        [],
      ),
    ).toBeUndefined();
  });
  test('files that do not fit say the room left', () => {
    expect(
      quotaNote(
        quota,
        [
          { name: 'a', size: 25 },
          { name: 'b', size: 16 },
        ],
        [],
      ),
    ).toEqual({ room: 40 });
  });
  test('a file replacing one of the same name counts what it adds', () => {
    expect(quotaNote(quota, [{ name: 'A.iso', size: 70 }], [{ name: 'a.iso', size: 30 }])).toBeUndefined();
  });
  test('no room left says so, unless the files to go add nothing', () => {
    const fullQuota = { quotaBytes: 100, usedBytes: 100 };
    expect(quotaNote(fullQuota, [], [])).toBe('full');
    expect(quotaNote(fullQuota, [{ name: 'a', size: 1 }], [])).toBe('full');
    expect(quotaNote(fullQuota, [{ name: 'a', size: 10 }], [{ name: 'a', size: 10 }])).toBeUndefined();
  });
});
