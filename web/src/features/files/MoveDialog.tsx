import { Fragment, useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import { ChevronRight, Folder } from 'lucide-react';
import { $api, api, errorMessage, type FileEntry } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { useFilesChanged } from './FileBrowser';

type MoveDialogProps = { entry: FileEntry; from: string; own: boolean; onClose: () => void };

/** Chooses a folder of the library, or of a friend's own, to move entry into, starting where it is. */
export function MoveDialog({ entry, from, own, onClose }: MoveDialogProps) {
  const [dir, setDir] = useState(from);
  const listing = $api.useQuery('get', own ? '/me/files' : '/files', { params: { query: { path: dir } } });
  const changed = useFilesChanged();
  const move = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST(own ? '/me/files/move' : '/files/move', {
        body: { paths: [entry.path], to: dir },
      });
      if (error) throw error;
    },
    onSuccess: async () => {
      onClose();
      await changed();
    },
  });
  const names = dir ? dir.split('/') : [];
  const data = listing.data;
  // Into itself, or where it already is, it cannot go.
  const self = dir === entry.path || dir.startsWith(`${entry.path}/`);
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[560px]">
        <DialogHeader>
          <DialogTitle>{m.files_move_title({ name: entry.name })}</DialogTitle>
        </DialogHeader>
        <nav aria-label={m.files_path()} className="flex flex-wrap items-center gap-0.5">
          <Step label={own ? m.files_own_title() : m.files_title()} onClick={() => setDir('')} current={!dir} />
          {names.map((name, i) => (
            <Fragment key={i}>
              <ChevronRight size={14} aria-hidden className="text-faint-foreground" />
              <Step
                label={name}
                onClick={() => setDir(names.slice(0, i + 1).join('/'))}
                current={i === names.length - 1}
              />
            </Fragment>
          ))}
        </nav>
        <div className="h-[320px] overflow-y-auto rounded-lg border border-border">
          {listing.isPending && <p className="p-4 text-subtle-foreground">{m.common_loading()}</p>}
          {listing.isError && (
            <p role="alert" className="p-4 text-destructive">
              {errorMessage(listing.error)}
            </p>
          )}
          {data && (
            <ul>
              {data.entries
                .filter((e) => e.dir && e.path !== entry.path)
                .map((e) => (
                  <li key={e.path}>
                    <button
                      type="button"
                      onClick={() => setDir(e.path)}
                      className="flex w-full items-center gap-2.5 px-4 py-2 text-left hover:bg-accent pointer-coarse:min-h-tap"
                    >
                      <Folder size={17} aria-hidden className="shrink-0 text-subtle-foreground" />
                      <span className="truncate">{e.name}</span>
                    </button>
                  </li>
                ))}
            </ul>
          )}
        </div>
        {move.error && (
          <p role="alert" className="text-[13px] text-destructive">
            {errorMessage(move.error)}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            {m.common_cancel()}
          </Button>
          <Button
            disabled={!data || data.closed || self || dir === from || move.isPending}
            onClick={() => move.mutate()}
          >
            {m.files_move_here()}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function Step({ label, onClick, current }: { label: string; onClick: () => void; current: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={current ? 'location' : undefined}
      className={cn('rounded-md px-1.5 py-0.5 hover:bg-accent', current ? 'font-semibold' : 'text-subtle-foreground')}
    >
      {label}
    </button>
  );
}
