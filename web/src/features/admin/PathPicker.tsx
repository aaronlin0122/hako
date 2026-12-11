import { useState, type ReactNode } from 'react';
import { $api, errorMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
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
    <Dialog open={open} onClose={onClose} title={title} wide>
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
        <input
          aria-label={m.picker_location()}
          value={typed}
          placeholder={m.picker_places()}
          onChange={(e) => setTyped(e.target.value)}
          className="h-9 min-w-0 flex-1 rounded-md border border-line bg-bg px-3 font-mono text-[13px] outline-none placeholder:text-fg-faint focus:border-accent"
        />
      </form>

      <div className="h-[420px] overflow-y-auto rounded-lg border border-line">
        {listing.isError && (
          <p role="alert" className="p-4 text-accent">
            {errorMessage(listing.error)}
          </p>
        )}
        {listing.isPending && <p className="p-4 text-fg-subtle">{m.common_loading()}</p>}
        {data && !folder && (
          <ul>
            {data.places.map((p) => (
              <li key={p.path}>
                <Row icon="folder" onOpen={() => go(p.path)} label={p.kind === 'library' ? m.picker_library() : p.path}>
                  {p.kind === 'library' && <span className="font-mono text-[12.5px] text-fg-subtle">{p.path}</span>}
                </Row>
              </li>
            ))}
          </ul>
        )}
        {data && folder && data.entries.length === 0 && <p className="p-4 text-fg-subtle">{m.picker_empty()}</p>}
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
                  {!e.dir && <span className="text-[12.5px] text-fg-subtle tabular-nums">{formatBytes(e.size)}</span>}
                </Row>
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="flex items-center gap-2">
        <span className="min-w-0 flex-1 truncate font-mono text-[12.5px] text-fg-subtle">{file || folder}</span>
        <Button variant="ghost" onClick={onClose}>
          {m.common_cancel()}
        </Button>
        <Button disabled={!folder || !data} onClick={() => choose(file || folder)}>
          {file ? m.picker_choose_file() : m.picker_choose_folder()}
        </Button>
      </div>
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
        'flex w-full cursor-pointer items-center gap-3 border-b border-line-soft px-3 py-2 text-left hover:bg-hover disabled:cursor-default disabled:text-fg-faint disabled:hover:bg-transparent',
        selected && 'bg-hover',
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
        className="shrink-0 text-fg-subtle"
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
