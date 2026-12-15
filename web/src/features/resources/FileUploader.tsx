import { useQueryClient } from '@tanstack/react-query';
import { useBlocker } from '@tanstack/react-router';
import { invalidatePaths } from '@/api/queries';
import { $api, errorMessage, type UnfinishedUpload } from '@/api/client';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { ChevronUp, CircleAlert, CircleCheck, Upload, X } from 'lucide-react';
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
import { formatBytes, formatWhen } from '@/lib/format';
import { useArmed } from '@/lib/use-armed';
import { dropped, forgetHandOff, handedTo, picked, quotaNote, uploadFile, type Picked } from './upload';
import { m } from '@/paraglide/messages';
import { baseName } from './tree';

type Item = Picked & {
  key: number;
  sent: number;
  state: 'waiting' | 'sending' | 'done' | 'failed';
  error?: string;
  /** Sent whole, and since shown among the resource's files. */
  listed?: boolean;
};

const fileKey = (name: string, size: number) => `${name.toLowerCase()}\0${size}`;

/** Pick or drop files; they are sent one at a time with progress. */
type FileUploaderProps = {
  resourceId: number;
  /** The resource's files: one picked again with the same name and size is not sent twice. */
  existing: readonly { name: string; size: number }[];
  /** The viewer's uploads to it that stopped part way. */
  unfinished: readonly UnfinishedUpload[];
  onBusy: (busy: boolean) => void;
};

export function FileUploader({ resourceId, existing, unfinished, onBusy }: FileUploaderProps) {
  const nextKey = useRef(0);
  // Files picked before the resource was made start at once.
  const [items, setItems] = useState<Item[]>(() => toItems(handedTo(resourceId) ?? [], nextKey));
  useEffect(() => forgetHandOff(resourceId), [resourceId]);
  const [skipped, setSkipped] = useState(0);
  // A file sent whole counts as the resource's until its list shows it;
  // from then on the list says, so one deleted since can be sent again.
  const [listedFrom, setListedFrom] = useState(existing);
  if (listedFrom !== existing) {
    setListedFrom(existing);
    const now = new Set(existing.map((f) => fileKey(f.name, f.size)));
    setItems((list) =>
      list.map((it) =>
        it.state === 'done' && !it.listed && now.has(fileKey(it.name, it.file.size)) ? { ...it, listed: true } : it,
      ),
    );
  }
  const { data: mine } = $api.useQuery('get', '/resources/mine');
  const queryClient = useQueryClient();
  const busy = useRef(false);
  // Made with the page, and aborted as it goes (StrictMode mounts it twice).
  const abort = useRef<AbortController>(null);

  useEffect(() => {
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
      .then((file) => {
        // Under the name the server gave it, as the file list will show it.
        update({ state: 'done', name: file.name });
        // The quota below counts this file once the server has it as used.
        void invalidatePaths(queryClient, '/resources/mine');
      })
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === 'AbortError') {
          // Mounted again (StrictMode), it waits to be sent anew.
          if (abort.current?.signal !== signal) update({ state: 'waiting' });
          return;
        }
        update({ state: 'failed', error: errorMessage(err) });
      })
      .finally(() => {
        busy.current = false;
        setItems((list) => [...list]); // look for the next one
      });
  }, [items, resourceId, queryClient]);

  const add = (files: Picked[]) => {
    // Picking a folder again resumes it: what already arrived whole is left
    // out, and so is what is still queued. One that failed is tried again,
    // as the file picked now.
    const key = fileKey;
    // Sent whole by this page and not yet in the resource's list count as arrived.
    const have = new Set([
      ...existing.map((f) => key(f.name, f.size)),
      ...items.filter((it) => it.state === 'done' && !it.listed).map((it) => key(it.name, it.file.size)),
    ]);
    const queued = new Set(items.filter((it) => it.state !== 'done').map((it) => key(it.name, it.file.size)));
    const fresh = files.filter((f) => !have.has(key(f.name, f.file.size)));
    const again = new Map(fresh.map((f) => [key(f.name, f.file.size), f]));
    const added = toItems(
      fresh.filter((f) => !queued.has(key(f.name, f.file.size))),
      nextKey,
    );
    setSkipped(files.length - fresh.length);
    setItems((list) => [
      ...list
        .filter((it) => it.state !== 'done')
        .map((it) => {
          const f = it.state === 'failed' && again.get(key(it.name, it.file.size));
          return f ? { ...it, file: f.file, sent: 0, state: 'waiting' as const, error: undefined } : it;
        }),
      ...added,
    ]);
  };

  const pending = items.filter((it) => it.state === 'waiting' || it.state === 'sending');
  // The server already holds room for the file being sent and for each it
  // has part of: only those not started yet are still to count.
  const started = new Set(unfinished.map((u) => u.name.toLowerCase()));
  const quota = quotaNote(
    mine,
    pending
      .filter((it) => it.state === 'waiting' && !started.has(it.name.toLowerCase()))
      .map((it) => ({ name: it.name, size: it.file.size })),
    existing,
  );
  // Those this page is not sending, has not finished, nor shows in its own list.
  const shown = new Set(items.map((it) => it.name.toLowerCase()));
  const stopped = unfinished.filter((u) => !shown.has(u.name.toLowerCase()));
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

  return (
    <section className="flex flex-col gap-3">
      <DropZone onPick={add}>
        <span className="text-[13px] text-subtle-foreground">{m.upload_resume_hint()}</span>
        {quota && (
          <span role="status" className="text-[13px] text-foreground">
            {quota === 'full' ? m.upload_quota_full() : m.upload_over_quota({ size: formatBytes(quota.room) })}
          </span>
        )}
        {skipped > 0 && (
          <span role="status" className="text-[13px] text-muted-foreground">
            {m.upload_skipped({ count: skipped })}
          </span>
        )}
      </DropZone>
      {stopped.length > 0 && <UnfinishedUploads resourceId={resourceId} uploads={stopped} />}
      {items.length > 0 && (
        <UploadToast
          items={items}
          onRetry={retry}
          onClose={() => {
            setItems((list) => list.filter((it) => it.state === 'waiting' || it.state === 'sending'));
            // What failed part way is listed below the drop area from now on.
            void invalidatePaths(queryClient, '/resources');
          }}
        />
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

/** Uploads that stopped part way, each to go on with by picking the file again or to cancel. */
function UnfinishedUploads({ resourceId, uploads }: { resourceId: number; uploads: readonly UnfinishedUpload[] }) {
  return (
    <div className="flex flex-col gap-1 rounded-2xl border border-border px-4 py-3">
      <h3 className="font-medium text-foreground">{m.upload_unfinished_title()}</h3>
      <p className="text-[13px] text-subtle-foreground">{m.upload_unfinished_hint()}</p>
      <ul className="mt-1 flex flex-col">
        {uploads.map((u) => (
          <UnfinishedRow key={u.id} resourceId={resourceId} upload={u} />
        ))}
      </ul>
    </div>
  );
}

function UnfinishedRow({ resourceId, upload: u }: { resourceId: number; upload: UnfinishedUpload }) {
  const queryClient = useQueryClient();
  // What arrived is thrown away: the first tap asks.
  const [confirming, setConfirming] = useArmed<true>();
  const cancel = $api.useMutation('delete', '/resources/{id}/uploads/{uploadId}', {
    // The quota counts it no longer.
    onSuccess: () => invalidatePaths(queryClient, '/resources'),
  });
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-0.5 py-1">
      <span className="min-w-0 flex-1 wrap-anywhere text-foreground">{u.name}</span>
      <span className="text-[13px] text-subtle-foreground tabular-nums">
        {m.upload_unfinished_progress({
          received: formatBytes(u.received),
          size: formatBytes(u.size),
          when: formatWhen(u.expires),
        })}
      </span>
      <Button
        size="sm"
        variant="ghost"
        disabled={cancel.isPending}
        onClick={() =>
          confirming ? cancel.mutate({ params: { path: { id: resourceId, uploadId: u.id } } }) : setConfirming(true)
        }
        onBlur={() => setConfirming(undefined)}
      >
        {confirming ? m.upload_unfinished_confirm() : m.upload_unfinished_cancel()}
      </Button>
      {cancel.error && <p className="w-full text-[13px] text-destructive">{errorMessage(cancel.error)}</p>}
    </li>
  );
}

/** Files to send in name order, as a folder lists them: the browser hands them over in its own. */
function toItems(files: readonly Picked[], nextKey: { current: number }): Item[] {
  return [...files]
    .sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }))
    .map((f): Item => ({ ...f, key: nextKey.current++, sent: 0, state: 'waiting' }));
}

/** Where files are dropped, or picked one by one or as a folder; what to say about them goes under the buttons. */
export function DropZone({
  onPick,
  actions,
  children,
}: {
  onPick: (files: Picked[]) => void;
  /** More ways to choose, beside the two pickers. */
  actions?: ReactNode;
  children?: ReactNode;
}) {
  const [dragging, setDragging] = useState(false);
  const filesInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  useEffect(() => folderInput.current?.setAttribute('webkitdirectory', ''), []);

  // A file dropped just outside the drop area would make the browser open it
  // and leave the page; while the drop area is here, such a drop does nothing.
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

  const choose = (list: FileList | null) => {
    if (list) onPick(picked(list));
  };
  return (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={(e) => {
        e.preventDefault();
        setDragging(false);
        void dropped(e.dataTransfer).then(onPick);
      }}
      className={cn(
        'flex flex-col items-center gap-3 rounded-2xl border border-dashed px-6 py-8 text-center',
        dragging ? 'border-foreground bg-accent' : 'border-border',
      )}
    >
      <span className="text-muted-foreground pointer-coarse:hidden">{m.upload_drop_here()}</span>
      <div className="flex gap-2">
        <Button variant="outline" size="sm" onClick={() => filesInput.current?.click()}>
          {m.upload_pick_files()}
        </Button>
        {/* Phones cannot pick a folder: iOS gives a picker of one file instead. */}
        <Button
          variant="outline"
          size="sm"
          className="pointer-coarse:hidden"
          onClick={() => folderInput.current?.click()}
        >
          {m.upload_pick_folder()}
        </Button>
        {actions}
      </div>
      <input
        ref={filesInput}
        type="file"
        multiple
        hidden
        onChange={(e) => {
          choose(e.target.files);
          e.target.value = '';
        }}
      />
      <input
        ref={folderInput}
        type="file"
        hidden
        onChange={(e) => {
          choose(e.target.files);
          e.target.value = '';
        }}
      />
      {children}
    </div>
  );
}

type UploadToastProps = {
  items: Item[];
  onRetry: (which: (it: Item) => boolean) => void;
  /** Clears what finished or failed; only offered once nothing is being sent. */
  onClose: () => void;
};

/**
 * The uploads as a toast in the corner: how far along all of them are, and
 * opened, each file with its own progress and a retry for those that failed.
 */
function UploadToast({ items, onRetry, onClose }: UploadToastProps) {
  const [open, setOpen] = useState(false);
  const done = items.filter((it) => it.state === 'done').length;
  const failed = items.filter((it) => it.state === 'failed').length;
  const current = items.find((it) => it.state === 'sending');
  const sending = items.some((it) => it.state === 'waiting' || it.state === 'sending');
  const size = items.reduce((n, it) => n + it.file.size, 0);
  const sent = items.reduce((n, it) => n + (it.state === 'done' ? it.file.size : it.sent), 0);
  const Icon = sending ? Upload : failed > 0 ? CircleAlert : CircleCheck;
  const title = sending
    ? m.upload_toast_sending({ done, count: items.length })
    : failed > 0
      ? m.upload_toast_failed({ count: failed })
      : m.upload_toast_done({ count: done });

  return createPortal(
    <div
      role="region"
      aria-label={m.upload_toast_label()}
      className="fixed right-4 bottom-4 z-50 flex w-[min(380px,calc(100vw-2rem))] flex-col overflow-hidden rounded-xl border border-border bg-popover text-popover-foreground shadow-lg max-md:[body:has([data-slot=mobile-nav])_&]:bottom-[calc(4.25rem+env(safe-area-inset-bottom))] max-sm:[body:has([data-slot=mobile-nav]):has([data-slot=audio-bar]:not([hidden]))_&]:bottom-[calc(11rem+env(safe-area-inset-bottom))] sm:max-md:[body:has([data-slot=mobile-nav]):has([data-slot=audio-bar]:not([hidden]))_&]:bottom-[calc(9.25rem+env(safe-area-inset-bottom))] md:[body:has([data-slot=audio-bar]:not([hidden]))_&]:bottom-24"
    >
      <div className="flex items-start gap-3 p-4">
        <Icon
          size={18}
          aria-hidden
          className={cn('mt-0.5 shrink-0', !sending && failed > 0 ? 'text-destructive' : 'text-muted-foreground')}
        />
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen((o) => !o)}
          className="flex min-w-0 flex-1 cursor-pointer flex-col gap-1 text-left outline-none focus-visible:underline"
        >
          <span className="font-medium">{title}</span>
          <span className="truncate text-[13px] text-muted-foreground tabular-nums">
            {current ? `${baseName(current.name)} · ` : ''}
            {formatBytes(sent)} / {formatBytes(size)}
          </span>
        </button>
        <button
          type="button"
          aria-label={open ? m.upload_toast_hide() : m.upload_toast_show()}
          title={open ? m.upload_toast_hide() : m.upload_toast_show()}
          onClick={() => setOpen((o) => !o)}
          className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground pointer-coarse:size-tap"
        >
          <ChevronUp size={16} className={cn('transition-transform', open && 'rotate-180')} />
        </button>
        {!sending && (
          <button
            type="button"
            aria-label={m.common_close()}
            title={m.common_close()}
            onClick={onClose}
            className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground pointer-coarse:size-tap"
          >
            <X size={16} />
          </button>
        )}
      </div>
      <Progress
        aria-label={m.upload_toast_label()}
        value={size > 0 ? (sent / size) * 100 : 0}
        className="mx-4 mb-4 w-auto"
      />
      {open && (
        <div className="flex max-h-[min(50vh,420px)] flex-col border-t border-border-soft">
          {failed > 1 && (
            <div className="flex justify-end border-b border-border-soft px-2 py-1">
              <Button size="sm" variant="ghost" onClick={() => onRetry(() => true)}>
                {m.upload_retry_all({ count: failed })}
              </Button>
            </div>
          )}
          <ul className="flex flex-col divide-y divide-border-soft overflow-y-auto overscroll-contain">
            {items.map((it) => (
              <UploadRow key={it.key} item={it} onRetry={() => onRetry((x) => x.key === it.key)} />
            ))}
          </ul>
        </div>
      )}
    </div>,
    document.body,
  );
}

/** One file: its name and folder, where it stands, and its own progress while it is sent. */
function UploadRow({ item: it, onRetry }: { item: Item; onRetry: () => void }) {
  const cut = it.name.lastIndexOf('/');
  return (
    <li className="flex flex-col gap-1.5 px-4 py-2.5">
      <div className="flex items-center gap-3">
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="truncate text-[13px]" title={it.name}>
            {baseName(it.name)}
          </span>
          {cut > 0 && <span className="truncate text-[12px] text-subtle-foreground">{it.name.slice(0, cut)}</span>}
        </span>
        {it.state === 'failed' ? (
          <Button
            size="sm"
            variant="ghost"
            aria-label={m.common_action_for({ action: m.upload_retry(), name: it.name })}
            onClick={onRetry}
          >
            {m.upload_retry()}
          </Button>
        ) : (
          <span className="shrink-0 text-[12px] text-subtle-foreground tabular-nums">
            {it.state === 'done'
              ? m.common_done()
              : it.state === 'waiting'
                ? m.upload_waiting({ size: formatBytes(it.file.size) })
                : `${formatBytes(it.sent)} / ${formatBytes(it.file.size)}`}
          </span>
        )}
      </div>
      {it.state === 'sending' && (
        <Progress
          aria-label={m.upload_progress({ name: it.name })}
          value={(it.file.size > 0 ? it.sent / it.file.size : 0) * 100}
        />
      )}
      {it.error && (
        <span role="alert" className="text-[12px] text-destructive">
          {it.error}
        </span>
      )}
    </li>
  );
}
