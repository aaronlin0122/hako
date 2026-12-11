import { useState, type ReactNode } from 'react';
import { $api, errorMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { cn } from '@/lib/cn';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

const lastFolderKey = 'hako.picker.folder';

type PathPickerProps = {
  open: boolean;
  onClose: () => void;
  onChoose: (path: string) => void;
  /** video: only video files can be chosen; any: every file; folder: no file. Folders always can. */
  accept: 'video' | 'any' | 'folder';
  title: string;
};

/** A dialog that browses this computer's folders, for choosing what to import or where to keep backups. */
export function PathPicker({ open, onClose, onChoose, accept, title }: PathPickerProps) {
  // Opens where the last choice was made: downloads tend to land in one place.
  const [folder, setFolder] = useState(() => localStorage.getItem(lastFolderKey) ?? '');
  const [typed, setTyped] = useState(folder);
  const [file, setFile] = useState('');
  const listing = $api.useQuery('get', '/admin/browse', { params: { query: { path: folder } } }, { enabled: open });

  const go = (path: string) => {
    setFolder(path);
    setTyped(path);
    setFile('');
  };
  const choose = (path: string) => {
    if (folder) localStorage.setItem(lastFolderKey, folder);
    onChoose(path);
  };
  const canTake = (e: { dir: boolean; video: boolean }) => e.dir || accept === 'any' || (accept === 'video' && e.video);
  const data = listing.data;

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[760px]">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            go(typed.trim());
          }}
        >
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-9 shrink-0"
            disabled={!folder}
            onClick={() => go(data?.parent ?? '')}
          >
            {m.picker_up()}
          </Button>
          <Button type="button" variant="outline" size="sm" className="h-9 shrink-0" onClick={() => go('')}>
            {m.picker_places()}
          </Button>
          <Input
            aria-label={m.picker_location()}
            value={typed}
            placeholder={m.picker_places()}
            onChange={(e) => setTyped(e.target.value)}
            className="h-9 flex-1 rounded-md bg-background font-mono md:text-[13px]"
          />
        </form>

        <div className="h-[420px] overflow-y-auto rounded-lg border border-border">
          {listing.isError && (
            <p role="alert" className="p-4 text-primary">
              {errorMessage(listing.error)}
            </p>
          )}
          {listing.isPending && <p className="p-4 text-subtle-foreground">{m.common_loading()}</p>}
          {data && !folder && (
            <ul>
              {data.places.map((p) => (
                <li key={p.path}>
                  <Row
                    icon="folder"
                    onOpen={() => go(p.path)}
                    label={p.kind === 'library' ? m.picker_library() : p.path}
                  >
                    {p.kind === 'library' && (
                      <span className="font-mono text-[12.5px] text-subtle-foreground">{p.path}</span>
                    )}
                  </Row>
                </li>
              ))}
            </ul>
          )}
          {data && folder && data.entries.length === 0 && (
            <p className="p-4 text-subtle-foreground">{m.picker_empty()}</p>
          )}
          {data && folder && (
            <ul>
              {data.entries.map((e) => (
                <li key={e.path}>
                  <Row
                    icon={e.dir ? 'folder' : 'file'}
                    label={e.name}
                    disabled={!canTake(e)}
                    selected={file === e.path}
                    onOpen={() => (e.dir ? go(e.path) : choose(e.path))}
                    onSelect={e.dir ? undefined : () => setFile(e.path)}
                  >
                    {!e.dir && (
                      <span className="text-[12.5px] text-subtle-foreground tabular-nums">{formatBytes(e.size)}</span>
                    )}
                  </Row>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="flex items-center gap-2">
          <span className="min-w-0 flex-1 truncate font-mono text-[12.5px] text-subtle-foreground">
            {file || folder}
          </span>
          <Button variant="ghost" onClick={onClose}>
            {m.common_cancel()}
          </Button>
          <Button disabled={!folder || !data} onClick={() => choose(file || folder)}>
            {file ? m.picker_choose_file() : m.picker_choose_folder()}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

type RowProps = {
  icon: 'folder' | 'file';
  label: string;
  disabled?: boolean;
  selected?: boolean;
  /** A click on a folder, or a double click on a file. */
  onOpen: () => void;
  /** A click on a file. */
  onSelect?: (() => void) | undefined;
  children?: ReactNode;
};

function Row({ icon, label, disabled, selected, onOpen, onSelect, children }: RowProps) {
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onSelect ?? onOpen}
      onDoubleClick={onSelect ? onOpen : undefined}
      className={cn(
        'flex w-full cursor-pointer items-center gap-3 border-b border-border-soft px-3 py-2 text-left hover:bg-accent disabled:cursor-default disabled:text-faint-foreground disabled:hover:bg-transparent',
        selected && 'bg-accent',
      )}
    >
      <svg
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        aria-hidden
        className="shrink-0 text-subtle-foreground"
      >
        {icon === 'folder' ? (
          <path d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4l2 2.5h9A1.5 1.5 0 0 1 21 9v9.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z" />
        ) : (
          <path d="M6 3h8l4 4v14H6zM14 3v4h4" />
        )}
      </svg>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {children}
    </button>
  );
}
