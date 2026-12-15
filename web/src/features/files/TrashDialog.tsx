import { useMutation } from '@tanstack/react-query';
import { File, Folder } from 'lucide-react';
import { $api, api, errorMessage, type TrashedFile } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { daysUntil, formatBytes, formatWhen } from '@/lib/format';
import { useArmed } from '@/lib/use-armed';
import { m } from '@/paraglide/messages';
import { useFilesChanged } from './FileBrowser';

/** What is in the trash, each to put back where it was or delete for good. */
export function TrashDialog({ onClose }: { onClose: () => void }) {
  const list = $api.useQuery('get', '/files/trash');
  const items = list.data?.items;
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[640px]">
        <DialogHeader>
          <DialogTitle>{m.files_trash()}</DialogTitle>
        </DialogHeader>
        <p className="text-[14px] text-muted-foreground">{m.files_trash_intro()}</p>
        <div className="max-h-[420px] overflow-y-auto rounded-lg border border-border">
          {list.isPending && <p className="p-4 text-subtle-foreground">{m.common_loading()}</p>}
          {list.isError && (
            <p role="alert" className="p-4 text-destructive">
              {errorMessage(list.error)}
            </p>
          )}
          {items?.length === 0 && <p className="p-4 text-subtle-foreground">{m.files_trash_empty()}</p>}
          {items && items.length > 0 && (
            <ul className="divide-y divide-border-soft">
              {items.map((t) => (
                <TrashedRow key={t.id} item={t} />
              ))}
            </ul>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function TrashedRow({ item }: { item: TrashedFile }) {
  const changed = useFilesChanged();
  const restore = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST('/files/trash/{id}/restore', { params: { path: { id: item.id } } });
      if (error) throw error;
    },
    onSuccess: changed,
  });
  const purge = useMutation({
    mutationFn: async () => {
      const { error } = await api.DELETE('/files/trash/{id}', { params: { path: { id: item.id } } });
      if (error) throw error;
    },
    onSuccess: changed,
  });
  const [armed, arm] = useArmed<true>();
  const error = restore.error ?? purge.error;
  const busy = restore.isPending || purge.isPending;
  return (
    <li className="flex flex-col gap-1.5 px-4 py-3">
      <div className="flex items-center gap-2.5">
        {item.dir ? (
          <Folder size={17} aria-hidden className="shrink-0 text-subtle-foreground" />
        ) : (
          <File size={17} aria-hidden className="shrink-0 text-faint-foreground" />
        )}
        <span className="min-w-0 flex-1 truncate font-medium">{item.name}</span>
        <Button size="sm" variant="outline" disabled={busy} onClick={() => restore.mutate()}>
          {m.files_trash_restore()}
        </Button>
        <Button
          size="sm"
          variant={armed ? 'destructive' : 'ghost'}
          disabled={busy}
          onClick={() => (armed ? purge.mutate() : arm(true))}
        >
          {armed ? m.common_confirm_delete() : m.files_trash_purge()}
        </Button>
      </div>
      <p className="text-[13px] text-subtle-foreground">
        {m.files_trash_detail({
          from: item.original,
          when: formatWhen(item.deletedAt),
          size: formatBytes(item.size),
          days: Math.max(0, daysUntil(item.goneAt)),
        })}
      </p>
      {error && (
        <p role="alert" className="text-[13px] text-destructive">
          {errorMessage(error)}
        </p>
      )}
    </li>
  );
}
