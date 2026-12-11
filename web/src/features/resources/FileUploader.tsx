import { useQueryClient } from '@tanstack/react-query';
import { invalidatePaths } from '@/api/queries';
import { useEffect, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { cn } from '@/lib/cn';
import { formatBytes } from '@/lib/format';
import { dropped, picked, uploadFile, type Picked } from './upload';
import { m } from '@/paraglide/messages';

type Item = Picked & { sent: number; state: 'waiting' | 'sending' | 'done' | 'failed'; error?: string };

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
    uploadFile(resourceId, items[index]!, (sent) => update({ sent }), abort.current.signal)
      .then(() => {
        update({ state: 'done' });
        void invalidatePaths(queryClient, '/resources');
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        update({ state: 'failed', error: err instanceof Error ? err.message : m.upload_failed() });
      })
      .finally(() => {
        busy.current = false;
        setItems((list) => [...list]); // look for the next one
      });
  }, [items, resourceId, queryClient]);

  const add = (files: Picked[]) => {
    const added = files.map((f): Item => ({ ...f, sent: 0, state: 'waiting' }));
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
          void dropped(e.dataTransfer).then(add);
        }}
        className={cn(
          'flex flex-col items-center gap-3 rounded-2xl border border-dashed px-6 py-8 text-center',
          dragging ? 'border-fg bg-hover' : 'border-line',
        )}
      >
        <span className="text-fg-muted">{m.upload_drop_here()}</span>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={() => filesInput.current?.click()}>
            {m.upload_pick_files()}
          </Button>
          <Button variant="outline" size="sm" onClick={() => folderInput.current?.click()}>
            {m.upload_pick_folder()}
          </Button>
        </div>
        <input
          ref={filesInput}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            if (e.target.files) add(picked(e.target.files));
            e.target.value = '';
          }}
        />
        <input
          ref={folderInput}
          type="file"
          hidden
          onChange={(e) => {
            if (e.target.files) add(picked(e.target.files));
            e.target.value = '';
          }}
        />
        <span className="text-[13px] text-fg-subtle">{m.upload_resume_hint()}</span>
      </div>
      {items.length > 0 && (
        <ul className="flex flex-col">
          {items.map((it, i) => (
            <li key={i} className="flex flex-col gap-1.5 border-b border-line-soft py-2.5">
              <div className="flex items-center gap-3">
                <span className="min-w-0 flex-1 truncate">{it.name}</span>
                <span className="text-[13px] text-fg-subtle tabular-nums">
                  {it.state === 'done'
                    ? m.common_done()
                    : it.state === 'waiting'
                      ? m.upload_waiting({ size: formatBytes(it.file.size) })
                      : `${formatBytes(it.sent)} / ${formatBytes(it.file.size)}`}
                </span>
                {it.state === 'failed' && (
                  <Button size="sm" variant="ghost" onClick={() => retry(i)}>
                    {m.upload_retry()}
                  </Button>
                )}
              </div>
              {it.state === 'sending' && (
                <ProgressBar label={m.upload_progress()} value={it.file.size > 0 ? it.sent / it.file.size : 0} />
              )}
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
