import { useQueryClient } from '@tanstack/react-query';
import { invalidatePaths } from '@/api/queries';
import { useEffect, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { cn } from '@/lib/cn';
import { formatBytes } from '@/lib/format';
import { uploadFile, uploadName } from './upload';

type Item = { file: File; sent: number; state: 'waiting' | 'sending' | 'done' | 'failed'; error?: string };

/** Pick or drop files; they are sent one at a time with progress. */
export function FileUploader({ resourceId }: { resourceId: number }) {
  const [items, setItems] = useState<Item[]>([]);
  const [dragging, setDragging] = useState(false);
  const filesInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const busy = useRef(false);
  const abort = useRef(new AbortController());

  useEffect(() => {
    folderInput.current?.setAttribute('webkitdirectory', '');
    const controller = abort.current;
    return () => controller.abort();
  }, []);

  // Send the next waiting file whenever nothing is being sent.
  useEffect(() => {
    if (busy.current) return;
    const index = items.findIndex((it) => it.state === 'waiting');
    if (index < 0) return;
    busy.current = true;
    const update = (patch: Partial<Item>) =>
      setItems((list) => list.map((it, i) => (i === index ? { ...it, ...patch } : it)));
    update({ state: 'sending' });
    uploadFile(resourceId, items[index]!.file, (sent) => update({ sent }), abort.current.signal)
      .then(() => {
        update({ state: 'done' });
        void invalidatePaths(queryClient, '/resources');
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        update({ state: 'failed', error: err instanceof Error ? err.message : '上傳失敗' });
      })
      .finally(() => {
        busy.current = false;
        setItems((list) => [...list]); // look for the next one
      });
  }, [items, resourceId, queryClient]);

  const add = (files: FileList | null) => {
    if (!files) return;
    const added = Array.from(files).map((file): Item => ({ file, sent: 0, state: 'waiting' }));
    setItems((list) => [...list.filter((it) => it.state !== 'done'), ...added]);
  };

  const retry = (index: number) =>
    setItems((list) =>
      list.map((it, i) => (i === index ? { ...it, sent: 0, state: 'waiting', error: undefined } : it)),
    );

  return (
    <section className="flex flex-col gap-3">
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          add(e.dataTransfer.files);
        }}
        className={cn(
          'flex flex-col items-center gap-3 rounded-lg border border-dashed px-6 py-8 text-center',
          dragging ? 'border-fg bg-hover' : 'border-line',
        )}
      >
        <span className="text-fg-muted">把檔案拖到這裡，或</span>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={() => filesInput.current?.click()}>
            選檔案
          </Button>
          <Button variant="outline" size="sm" onClick={() => folderInput.current?.click()}>
            選資料夾
          </Button>
        </div>
        <input
          ref={filesInput}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            add(e.target.files);
            e.target.value = '';
          }}
        />
        <input
          ref={folderInput}
          type="file"
          hidden
          onChange={(e) => {
            add(e.target.files);
            e.target.value = '';
          }}
        />
        <span className="text-[13px] text-fg-subtle">傳到一半斷掉或關掉頁面，再選一次同一個檔案就會接著傳。</span>
      </div>
      {items.length > 0 && (
        <ul className="flex flex-col">
          {items.map((it, i) => (
            <li key={i} className="flex flex-col gap-1.5 border-b border-line-soft py-2.5">
              <div className="flex items-center gap-3">
                <span className="min-w-0 flex-1 truncate">{uploadName(it.file)}</span>
                <span className="text-[13px] text-fg-subtle tabular-nums">
                  {it.state === 'done'
                    ? '完成'
                    : it.state === 'waiting'
                      ? `等待中 · ${formatBytes(it.file.size)}`
                      : `${formatBytes(it.sent)} / ${formatBytes(it.file.size)}`}
                </span>
                {it.state === 'failed' && (
                  <Button size="sm" variant="ghost" onClick={() => retry(i)}>
                    重試
                  </Button>
                )}
              </div>
              {it.state === 'sending' && <ProgressBar value={it.file.size > 0 ? it.sent / it.file.size : 0} />}
              {it.error && (
                <span role="alert" className="text-[13px] text-accent">
                  {it.error}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
