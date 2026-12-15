import { api, errorMessage, failureMessage, type Failure, type ResourceFile } from '@/api/client';
import { m } from '@/paraglide/messages';

/** A file to send and the path it gets inside the resource. */
export type Picked = { file: File; name: string };

type Sized = { name: string; size: number };

/**
 * What to say about the upload quota, given the files still to go: that
 * they need more than the room left (and how much that is), that there is
 * no room at all, or nothing. Each file counts whole, as the server holds
 * room for it; one that replaces a file of the same name counts only what
 * it adds. A quota of 0 is none.
 */
export function quotaNote(
  quota: { quotaBytes: number; usedBytes: number } | undefined,
  pending: readonly Sized[],
  existing: readonly Sized[],
): { room: number } | 'full' | undefined {
  if (!quota || quota.quotaBytes <= 0) return undefined;
  const room = quota.quotaBytes - quota.usedBytes;
  const replaced = new Map(existing.map((f) => [f.name.toLowerCase(), f.size]));
  const wanted = pending.reduce((n, f) => n + f.size - (replaced.get(f.name.toLowerCase()) ?? 0), 0);
  if (room <= 0) return pending.length === 0 || wanted > 0 ? 'full' : undefined;
  return wanted > room ? { room } : undefined;
}

// Files picked before their resource was made, by its id, for its page to send.
const handedOff = new Map<number, Picked[]>();

/** Leaves files for the page of the resource just made to send. */
export function handOff(resourceId: number, files: Picked[]) {
  handedOff.set(resourceId, files);
}

/** The files left for a resource's page, if any; they stay until forgotten. */
export function handedTo(resourceId: number): Picked[] | undefined {
  return handedOff.get(resourceId);
}

export function forgetHandOff(resourceId: number) {
  handedOff.delete(resourceId);
}

/** Picked files, with their folder too when a folder was picked. */
export function picked(files: FileList): Picked[] {
  return Array.from(files)
    .map((file) => ({ file, name: file.webkitRelativePath || file.name }))
    .filter((f) => !hidden(f.name));
}

// Files Windows drops into folders by itself; the browser cannot see that they are hidden.
const systemFiles = new Set(['desktop.ini', 'thumbs.db', 'ehthumbs.db']);

/**
 * Whether a path is or lies in a hidden file or folder, such as .DS_Store or
 * .git, or is one of the files Windows keeps in folders, such as Thumbs.db.
 */
export function hidden(name: string): boolean {
  const parts = name.split('/');
  return parts.some((part) => part.startsWith('.')) || systemFiles.has(parts.at(-1)!.toLowerCase());
}

/**
 * Dropped files, with every file inside a dropped folder. The entries must
 * be taken while the drop event lasts; reading them may come later.
 */
export function dropped(data: DataTransfer): Promise<Picked[]> {
  const entries = Array.from(data.items)
    .map((item) => item.webkitGetAsEntry())
    .filter((e): e is FileSystemEntry => e !== null);
  if (entries.length === 0) return Promise.resolve(picked(data.files));
  return Promise.all(entries.map(walk)).then((lists) => lists.flat());
}

async function walk(entry: FileSystemEntry): Promise<Picked[]> {
  // Hidden files such as .DS_Store are not wanted, and the server refuses them.
  if (hidden(entry.name)) return [];
  const name = entry.fullPath.replace(/^\//, '');
  if (entry.isFile) {
    // One unreadable file (locked, or gone since the drop) must not lose the rest.
    const file = await new Promise<File | null>((resolve) =>
      (entry as FileSystemFileEntry).file(resolve, () => resolve(null)),
    );
    return file ? [{ file, name }] : [];
  }
  const reader = (entry as FileSystemDirectoryEntry).createReader();
  const children: FileSystemEntry[] = [];
  // A folder is read in batches; an empty batch is the end.
  for (;;) {
    const batch = await new Promise<FileSystemEntry[]>((resolve) => reader.readEntries(resolve, () => resolve([])));
    if (batch.length === 0) break;
    children.push(...batch);
  }
  return (await Promise.all(children.map(walk))).flat();
}

/** Bytes per request; the server takes up to 64 MiB. */
const pieceSize = 16 << 20;
/** Waits before asking again after a dropped piece, in seconds; the last repeats. */
const backoff = [1, 2, 5, 10, 30];
/** Dropped pieces in a row before giving up. */
const maxTries = 10;

type Upload = { id: number; name: string; received: number; file?: ResourceFile | null };

/** How much of each end of a file its sample reads. */
const sampleEnd = 64 << 10;

/**
 * A fingerprint of a file's first and last bytes, for the server to take an
 * upload up again only for the same file: another of the same name and size
 * starts over. Its bytes, not its modified time, which an iPhone sets anew
 * each time a photo or video is picked. Not a secure hash: crypto.subtle
 * needs HTTPS, and the home network serves plain HTTP.
 */
export async function sample(file: Blob): Promise<string> {
  const head = new Uint8Array(await file.slice(0, sampleEnd).arrayBuffer());
  const tail = new Uint8Array(await file.slice(Math.max(sampleEnd, file.size - sampleEnd)).arrayBuffer());
  // Two 32-bit FNV-1a hashes with different seeds, over both ends.
  let a = 0x811c9dc5;
  let b = 0x01000193 ^ file.size;
  for (const bytes of [head, tail]) {
    for (const byte of bytes) {
      a = Math.imul(a ^ byte, 0x01000193);
      b = Math.imul(b ^ byte, 0x5bd1e995);
    }
  }
  const hex = (n: number) => (n >>> 0).toString(16).padStart(8, '0');
  return hex(a) + hex(b);
}

/** A piece that failed in a way sending it again might fix. */
class Dropped extends Error {}

/**
 * Sends one file in pieces with progress. A piece lost to a bad connection
 * is sent again after asking the server where it stopped, and starting the
 * same file again later (the 重試 button, or picking it again after
 * leaving the page) picks up from there too.
 */
export async function uploadFile(
  resourceId: number,
  { file, name }: Picked,
  onProgress: (sent: number) => void,
  signal: AbortSignal,
): Promise<ResourceFile> {
  const id = { path: { id: resourceId } };
  const body = { name, size: file.size, sample: await sample(file).catch(changed) };
  let tries = 0;
  let { data, error } = await api.POST('/resources/{id}/uploads', { params: id, body, signal });
  // A piece of it is still on its way from before, on a connection that
  // dropped: the server lets go of it within a minute.
  while (error?.code === 'upload_busy' && ++tries < maxTries) {
    await wait(backoff[Math.min(tries, backoff.length) - 1]!, signal);
    ({ data, error } = await api.POST('/resources/{id}/uploads', { params: id, body, signal }));
  }
  if (error) throw new Error(errorMessage(error));
  let up: Upload = data!;
  tries = 0;
  while (!up.file) {
    signal.throwIfAborted();
    onProgress(up.received);
    try {
      up = await sendPiece(resourceId, up, file, onProgress, signal);
      tries = 0;
    } catch (err) {
      // What arrived stays: the same file picked again from where it went
      // (moved, or on a drive that came back) goes on from there, and one
      // that changed is started over by the server.
      if (err instanceof Dropped && !(await readable(file))) changed();
      if (!(err instanceof Dropped) || ++tries >= maxTries) throw err;
      await wait(backoff[Math.min(tries, backoff.length) - 1]!, signal);
      const status = await api
        .GET('/resources/{id}/uploads/{uploadId}', { params: { path: { id: resourceId, uploadId: up.id } }, signal })
        // Still no connection: the next piece tries again, as one more try.
        .catch((e: unknown) => {
          signal.throwIfAborted();
          return e instanceof Error ? undefined : Promise.reject(e);
        });
      if (status?.data) up = status.data;
      else if (status?.response.status === 404) {
        // The last piece may have arrived with its answer lost: the file is then
        // in place, under the name the server gave it (up.name, not the one sent).
        const arrived = await placed(resourceId, up.name, file.size, signal);
        if (arrived) return arrived;
        throw new Error(errorMessage(status.error));
      }
    }
  }
  onProgress(file.size);
  return up.file;
}

/**
 * Whether the picked file can still be read: one changed, moved or deleted
 * after it was picked cannot, and the browser reports that as a dropped
 * connection.
 */
async function readable(file: File) {
  try {
    await file.slice(0, 1).arrayBuffer();
    return true;
  } catch {
    return false;
  }
}

/** Fails for a file that changed after it was picked. */
function changed(): never {
  throw new Error(m.upload_file_changed());
}

/** The resource's file of that name and size, if there is one. */
async function placed(resourceId: number, name: string, size: number, signal: AbortSignal) {
  const { data } = await api
    .GET('/resources/{id}', { params: { path: { id: resourceId } }, signal })
    .catch(() => ({ data: undefined }));
  return data?.files.find((f) => f.name.toLowerCase() === name.toLowerCase() && f.size === size);
}

/** Answers to a piece that asking where the upload stopped, and going on, fixes. */
const passing = new Set(['upload_offset', 'upload_busy', 'upload_incomplete', 'file_in_use']);

/**
 * Sends the piece that starts where the upload stopped. fetch cannot report
 * upload progress, so this uses XMLHttpRequest.
 */
function sendPiece(
  resourceId: number,
  up: Upload,
  file: File,
  onProgress: (sent: number) => void,
  signal: AbortSignal,
): Promise<Upload> {
  const piece = file.slice(up.received, Math.min(up.received + pieceSize, file.size));
  return new Promise<Upload>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', `/api/resources/${resourceId}/uploads/${up.id}?offset=${up.received}`);
    xhr.setRequestHeader('Content-Type', 'application/octet-stream');
    xhr.upload.onprogress = (e) => onProgress(up.received + e.loaded);
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        // Something on the way that answered in its stead: ask where it stopped.
        try {
          resolve(JSON.parse(xhr.responseText) as Upload);
        } catch {
          reject(new Dropped(m.upload_dropped()));
        }
        return;
      }
      let detail: string = m.upload_failed_status({ status: xhr.status });
      let code: Failure['code'] | undefined;
      try {
        const body = JSON.parse(xhr.responseText) as Partial<Failure>;
        if (typeof body.code === 'string') {
          code = body.code;
          detail = failureMessage({ code, params: body.params });
        }
      } catch {
        // not JSON: keep the generic message
      }
      // The piece did not start where the server stopped, the one before is
      // still being written, it arrived cut short, the file it completes is
      // open on Windows, or something in between gave up (5xx): asking where
      // it stopped and going on fixes these. Anything else would only fail again.
      const again = (code !== undefined && passing.has(code)) || xhr.status >= 500;
      reject(again ? new Dropped(detail) : new Error(detail));
    };
    xhr.onerror = () => reject(new Dropped(m.upload_dropped()));
    xhr.onabort = () => reject(new DOMException('aborted', 'AbortError'));
    const stop = () => xhr.abort();
    signal.addEventListener('abort', stop, { once: true });
    xhr.onloadend = () => signal.removeEventListener('abort', stop);
    xhr.send(piece);
  });
}

function wait(seconds: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const stop = () => {
      clearTimeout(timer);
      reject(new DOMException('aborted', 'AbortError'));
    };
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', stop);
      resolve();
    }, seconds * 1000);
    signal.addEventListener('abort', stop, { once: true });
  });
}
