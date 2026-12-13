/** A folder of a resource's files, built from their '/'-separated names. */
export type Folder<T> = {
  /** Its name, or for a chain of folders holding only one folder each, their names joined by '/'. */
  name: string;
  /** Its path from the top, ending in '/': unique among its siblings and theirs. */
  path: string;
  folders: Folder<T>[];
  files: T[];
  /** Files in it and under it. */
  count: number;
  size: number;
};

/**
 * The files as folders, as they were laid out on the uploader's disk. A
 * folder holding nothing but one folder is shown as one, so a deep path
 * with every file at its end is a single row. Folders come in the order
 * their first file does.
 */
export function fileTree<T extends { name: string; size: number }>(files: readonly T[]): Folder<T> {
  const root: Folder<T> = { name: '', path: '', folders: [], files: [], count: 0, size: 0 };
  for (const f of files) {
    const parts = f.name.split('/');
    let at = root;
    at.count++;
    at.size += f.size;
    for (const part of parts.slice(0, -1)) {
      let next = at.folders.find((d) => d.name === part);
      if (!next) {
        next = { name: part, path: `${at.path}${part}/`, folders: [], files: [], count: 0, size: 0 };
        at.folders.push(next);
      }
      next.count++;
      next.size += f.size;
      at = next;
    }
    at.files.push(f);
  }
  root.folders = root.folders.map(compact);
  return root;
}

function compact<T>(d: Folder<T>): Folder<T> {
  let folder = d;
  while (folder.files.length === 0 && folder.folders.length === 1) {
    const only = folder.folders[0]!;
    folder = { ...only, name: `${folder.name}/${only.name}` };
  }
  return { ...folder, folders: folder.folders.map(compact) };
}

/** A file's name without its folders. */
export function baseName(name: string): string {
  return name.slice(name.lastIndexOf('/') + 1);
}
