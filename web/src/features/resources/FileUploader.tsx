import { useQueryClient } from '@tanstack/react-query';
import { useBlocker } from '@tanstack/react-router';
import { invalidatePaths } from '@/api/queries';
import { $api, errorMessage } from '@/api/client';
import { useEffect, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Progress } from '@/components/ui/progress';
import { cn } from 'cn';
import { formatBytes } from '@/lib/format';
import { dropped, picked, uploadFile, type Picked } from './upload';
import { m } from '@/paraglide/messages';

type Item = Picked & { key: number; sent: number; state: 'waiting' | 'sending' | 'done' | 'failed'; error?: string };

/** Pick or drop files; they are sent one at a time with progress. */
type FileUploaderProps = {
  resourceId: number;
  /** The resource's files: one picked again with the same name and size is not sent twice. */
  existing: readonly { name: string; size: number }[];
  onBusy: (busy: boolean) => void;
};

export function FileUploader({ resourceId, existing, onBusy }: FileUploaderProps) {
  const [items, setItems] = useState<Item[]>([]);
  const [dragging, setDragging] = useState(false);
  const [skipped, setSkipped] = useState(0);
  const { data: mine } = $api.useQuery('get', '/resources/mine');
  const filesInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const busy = useRef(false);
  // Made with the page, and aborted as it goes (StrictMode mounts it twice).
  const abort = useRef<AbortController>(null);
  const nextKey = useRef(0);

  // A file dropped just outside the drop area would make the browser open it
  // and leave the page; while the uploader is here, such a drop does nothing.
  useEffect(() => {
    const ignore = (e: DragEvent) => {
      if (e.dataTransfer?.types.includes('Files')) e.preventDefault();
    };
    window.addEventListener('dragover', ignore);
    window.addEventListener('drop', ignore);
    return () => {
      window.removeEventListener('dragover', ignore);
      window.removeEventListener('drop', ignore);
    };
  }, []);

  useEffect(() => {
    folderInput.current?.setAttribute('webkitdirectory', '');
    const controller = new AbortController();
    abort.current = controller;
    return () => controller.abort();
  }, []);

  // Send the next waiting file whenever nothing is being sent.
  useEffect(() => {
    const signal = abort.current?.signal;
    if (busy.current || !signal) return;
    const next = items.find((it) => it.state === 'waiting');
    if (!next) return;
    busy.current = true;
    // By key, not position: adding files drops finished rows and shifts the rest.
    const update = (patch: Partial<Item>) =>
      setItems((list) => list.map((it) => (it.key === next.key ? { ...it, ...patch } : it)));
    update({ state: 'sending' });
    uploadFile(resourceId, next, (sent) => update({ sent }), signal)
      .then(() => {
        update({ state: 'done' });
        // The quota below counts this file once the server has it as used.
        void invalidatePaths(queryClient, '/resources/mine');
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        update({ state: 'failed', error: errorMessage(err) });
      })
      .finally(() => {
        busy.current = false;
        setItems((list) => [...list]); // look for the next one
      });
  }, [items, resourceId, queryClient]);

  const add = (files: Picked[]) => {
    // Picking a folder again resumes it: what already arrived whole is left out.
    const have = new Set(existing.map((f) => `${f.name.toLowerCase()}\0${f.size}`));
    const fresh = files.filter((f) => !have.has(`${f.name.toLowerCase()}\0${f.file.size}`));
    setSkipped(files.length - fresh.length);
    const added = fresh.map((f): Item => ({ ...f, key: nextKey.current++, sent: 0, state: 'waiting' }));
    setItems((list) => [...list.filter((it) => it.state !== 'done'), ...added]);
  };

  const pending = items.filter((it) => it.state === 'waiting' || it.state === 'sending');
  // The room left, when the files still to go need more than that. Each one
  // whole, as the server holds room for it; one that replaces a file of the
  // same name needs only what it adds.
  const room = mine && mine.quotaBytes > 0 ? mine.quotaBytes - mine.usedBytes : Infinity;
  const replaced = new Map(existing.map((f) => [f.name.toLowerCase(), f.size]));
  const wanted = pending.reduce((n, it) => n + it.file.size - (replaced.get(it.name.toLowerCase()) ?? 0), 0);
  const overQuota = room > 0 && wanted > room ? formatBytes(room) : undefined;
  const sending = pending.length > 0;
  useEffect(() => onBusy(sending), [sending, onBusy]);
  useEffect(() => () => onBusy(false), [onBusy]); // gone, so no longer sending
  // Refresh the resource once the queue runs dry, not after every file of a big folder.
  const idle = pending.length === 0 && items.some((it) => it.state === 'done');
  useEffect(() => {
    if (idle) void invalidatePaths(queryClient, '/resources');
  }, [idle, queryClient]);
  // Leaving the page stops the upload, so ask first.
  const blocker = useBlocker({ shouldBlockFn: () => true, disabled: pending.length === 0, withResolver: true });

  const retry = (which: (it: Item) => boolean) =>
    setItems((list) =>
      list.map((it) =>
        it.state === 'failed' && which(it) ? { ...it, sent: 0, state: 'waiting', error: undefined } : it,
      ),
    );
  const failed = items.filter((it) => it.state === 'failed').length;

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
          dragging ? 'border-foreground bg-accent' : 'border-border',
        )}
      >
        <span className="text-muted-foreground">{m.upload_drop_here()}</span>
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
        <span className="text-[13px] text-subtle-foreground">{m.upload_resume_hint()}</span>
        {(overQuota || (room <= 0 && (pending.length === 0 || wanted > 0))) && (
          <span role="status" className="text-[13px] text-foreground">
            {overQuota ? m.upload_over_quota({ size: overQuota }) : m.upload_quota_full()}
          </span>
        )}
        {skipped > 0 && (
          <span role="status" className="text-[13px] text-muted-foreground">
            {m.upload_skipped({ count: skipped })}
          </span>
        )}
      </div>
      {items.length > 1 && (
        <div className="flex items-center gap-3">
          <p className="flex-1 text-[13px] text-muted-foreground tabular-nums">
            {m.upload_summary({
              done: items.filter((it) => it.state === 'done').length,
              count: items.length,
              sent: formatBytes(items.reduce((n, it) => n + (it.state === 'done' ? it.file.size : it.sent), 0)),
              size: formatBytes(items.reduce((n, it) => n + it.file.size, 0)),
            })}
          </p>
          {failed > 1 && (
            <Button size="sm" variant="ghost" onClick={() => retry(() => true)}>
              {m.upload_retry_all({ count: failed })}
            </Button>
          )}
        </div>
      )}
      {items.length > 0 && (
        <ul className="flex flex-col">
          {items.map((it) => (
            <li key={it.key} className="flex flex-col gap-1.5 border-b border-border-soft py-2.5">
              <div className="flex items-center gap-3">
                <span className="min-w-0 flex-1 truncate">{it.name}</span>
                <span className="text-[13px] text-subtle-foreground tabular-nums">
                  {it.state === 'done'
                    ? m.common_done()
                    : it.state === 'waiting'
                      ? m.upload_waiting({ size: formatBytes(it.file.size) })
                      : `${formatBytes(it.sent)} / ${formatBytes(it.file.size)}`}
                </span>
                {it.state === 'failed' && (
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={m.common_action_for({ action: m.upload_retry(), name: it.name })}
                    onClick={() => retry((x) => x.key === it.key)}
                  >
                    {m.upload_retry()}
                  </Button>
                )}
              </div>
              {it.state === 'sending' && (
                <Progress
                  aria-label={m.upload_progress({ name: it.name })}
                  value={(it.file.size > 0 ? it.sent / it.file.size : 0) * 100}
                />
              )}
              {it.error && (
                <span role="alert" className="text-[13px] text-destructive">
                  {it.error}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      <AlertDialog open={blocker.status === 'blocked'} onOpenChange={(o) => !o && blocker.reset?.()}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{m.upload_leave_title()}</AlertDialogTitle>
            <AlertDialogDescription>{m.upload_leave_explain({ count: pending.length })}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{m.upload_leave_stay()}</AlertDialogCancel>
            <Button variant="destructive" onClick={() => blocker.proceed?.()}>
              {m.upload_leave_go()}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  );
}
