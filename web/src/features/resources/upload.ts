import type { ResourceFile } from '@/api/client';

/** The path a picked file gets inside the resource: its folder too, when a folder was picked. */
export function uploadName(file: File): string {
  return file.webkitRelativePath || file.name;
}

/**
 * Sends one file with progress. fetch cannot report upload progress, so
 * this uses XMLHttpRequest.
 */
export function uploadFile(
  resourceId: number,
  file: File,
  onProgress: (sent: number) => void,
  signal: AbortSignal,
): Promise<ResourceFile> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', `/api/resources/${resourceId}/files?name=${encodeURIComponent(uploadName(file))}`);
    xhr.setRequestHeader('Content-Type', 'application/octet-stream');
    xhr.upload.onprogress = (e) => onProgress(e.loaded);
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve(JSON.parse(xhr.responseText) as ResourceFile);
        return;
      }
      let detail = `上傳失敗（${xhr.status}）`;
      try {
        const body = JSON.parse(xhr.responseText) as { detail?: unknown };
        if (typeof body.detail === 'string') detail = body.detail;
      } catch {
        // not JSON: keep the generic message
      }
      reject(new Error(detail));
    };
    xhr.onerror = () => reject(new Error('連線中斷，請再傳一次'));
    xhr.onabort = () => reject(new DOMException('aborted', 'AbortError'));
    signal.addEventListener('abort', () => xhr.abort(), { once: true });
    xhr.send(file);
  });
}
