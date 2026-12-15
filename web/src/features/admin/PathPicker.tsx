import { Fragment, useEffect, useRef, useState, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { ChevronRight, File, Folder, FolderPlus, HardDrive } from 'lucide-react';
import { $api, errorMessage, type Place } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { cn } from 'cn';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

const lastFolderKey = 'hako.picker.folder';

/** A file the server reads as a manga volume, as comic.FormatOf does. */
const volumeFile = /\.(zip|cbz|rar|cbr|7z|cb7|pdf|epub)$/i;

type PathPickerProps = {
  open: boolean;
  onClose: () => void;
  onChoose: (path: string) => void;
  /**
   * video: only video files can be chosen; manga: only volume files (archives, PDF, EPUB); any: every
   * file; folder: no file. Folders always can.
   */
  accept: 'video' | 'manga' | 'any' | 'folder';
  title: string;
  /** Why the last choice was refused, for a choice taken while the picker stays open. */
  error?: unknown;
  /** A choice is being taken: no other until it is done. */
  busy?: boolean;
};

/**
 * A dialog that browses this computer's folders, for choosing what to import or where to keep things.
 * As in Windows, a click selects and a double click opens; the arrow at a folder's end opens it too.
 */
export function PathPicker({ open, onClose, onChoose, accept, title, error, busy }: PathPickerProps) {
  // Opens where the last choice was made: downloads tend to land in one place.
  const [folder, setFolder] = useState(() => localStorage.getItem(lastFolderKey) ?? '');
  const [typed, setTyped] = useState('');
  const [selected, setSelected] = useState<{ path: string; dir: boolean }>();
  const [naming, setNaming] = useState(false);
  const listing = $api.useQuery('get', '/admin/browse', { params: { query: { path: folder } } }, { enabled: open });

  const go = (path: string) => {
    setFolder(path);
    setTyped('');
    setSelected(undefined);
    setNaming(false);
  };
  const choose = (path: string) => {
    if (folder) localStorage.setItem(lastFolderKey, folder);
    onChoose(path);
  };
  const canTake = (e: { dir: boolean; video: boolean; name: string }) =>
    e.dir || accept === 'any' || (accept === 'video' && e.video) || (accept === 'manga' && volumeFile.test(e.name));
  const data = listing.data;
  // A deep path does not fit: keep the folder shown, at the end, in view.
  const crumbBar = useRef<HTMLElement>(null);
  useEffect(() => {
    crumbBar.current?.scrollTo({ left: crumbBar.current.scrollWidth });
  }, [data]);
  const chosen = selected?.path ?? folder;

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[760px]">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <div className="flex min-w-0 items-center gap-2">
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
          <nav
            ref={crumbBar}
            aria-label={m.picker_places()}
            className="flex min-w-0 flex-1 items-center overflow-x-auto"
          >
            <Crumb label={m.picker_places()} current={!folder} onClick={() => go('')} />
            {folder &&
              data &&
              shortCrumbs(data.crumbs).map((c, i, list) => (
                <Fragment key={c?.path ?? 'more'}>
                  <ChevronRight size={14} aria-hidden className="shrink-0 text-faint-foreground" />
                  {c ? (
                    <Crumb label={c.name} current={i === list.length - 1} onClick={() => go(c.path)} />
                  ) : (
                    <span className="shrink-0 px-1 text-subtle-foreground">…</span>
                  )}
                </Fragment>
              ))}
          </nav>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-9 shrink-0"
            disabled={!folder || !data}
            onClick={() => setNaming(true)}
          >
            <FolderPlus size={15} aria-hidden />
            {m.picker_new_folder()}
          </Button>
        </div>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (typed.trim()) go(typed.trim());
          }}
        >
          <Input
            aria-label={m.picker_location()}
            value={typed}
            placeholder={m.picker_location()}
            onChange={(e) => setTyped(e.target.value)}
            className="h-9 rounded-md bg-background font-mono md:text-[13px]"
          />
        </form>

        <div className="h-[400px] overflow-y-auto rounded-lg border border-border">
          {naming && data && (
            <NewFolder
              parent={data.path}
              onMade={(path) => {
                setNaming(false);
                setSelected({ path, dir: true });
              }}
              onCancel={() => setNaming(false)}
            />
          )}
          {listing.isError && (
            <p role="alert" className="p-4 text-destructive">
              {errorMessage(listing.error)}
            </p>
          )}
          {listing.isPending && <p className="p-4 text-subtle-foreground">{m.common_loading()}</p>}
          {data && !folder && (
            <Places
              places={data.places}
              selected={selected?.path}
              onSelect={(path) => setSelected({ path, dir: true })}
              onOpen={go}
            />
          )}
          {data && folder && data.entries.length === 0 && !naming && (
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
                    selected={selected?.path === e.path}
                    onSelect={() => setSelected({ path: e.path, dir: e.dir })}
                    onOpen={() => (e.dir ? go(e.path) : choose(e.path))}
                    opens={e.dir}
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

        {error != null && <p className="text-[13px] text-destructive">{errorMessage(error)}</p>}
        {/* On a phone the chosen path takes a line of its own and wraps: cut
            short, it would not say what was picked. */}
        <div className="flex flex-wrap items-center gap-2">
          <span className="min-w-0 flex-1 font-mono text-[12.5px] text-subtle-foreground max-sm:basis-full max-sm:wrap-anywhere sm:truncate">
            {chosen || (
              <>
                <span className="pointer-coarse:hidden">{m.picker_hint()}</span>
                <span className="hidden pointer-coarse:inline">{m.picker_hint_touch()}</span>
              </>
            )}
          </span>
          <Button variant="ghost" onClick={onClose}>
            {m.common_cancel()}
          </Button>
          <Button disabled={!chosen || !data || busy} onClick={() => choose(chosen)}>
            {selected && !selected.dir ? m.picker_choose_file() : m.picker_choose_folder()}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

type CrumbData = { name: string; path: string };

/** The drive and the last three folders, with undefined for those left out between. */
function shortCrumbs(crumbs: CrumbData[]): (CrumbData | undefined)[] {
  return crumbs.length <= 4 ? crumbs : [crumbs[0], undefined, ...crumbs.slice(-3)];
}

function Crumb({ label, current, onClick }: { label: string; current: boolean; onClick: () => void }) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      aria-current={current ? 'location' : undefined}
      onClick={onClick}
      title={label}
      className={cn('h-8 max-w-56 shrink-0 px-2 font-normal', current ? 'text-foreground' : 'text-muted-foreground')}
    >
      <span className="truncate">{label}</span>
    </Button>
  );
}

const shortcutLabels = {
  downloads: () => m.picker_downloads(),
  desktop: () => m.picker_desktop(),
  documents: () => m.picker_documents(),
  videos: () => m.picker_videos(),
};

/** Where browsing starts: the library, each person's own folders, and the drives. */
function Places({
  places,
  selected,
  onSelect,
  onOpen,
}: {
  places: Place[];
  selected: string | undefined;
  onSelect: (path: string) => void;
  onOpen: (path: string) => void;
}) {
  const owners = new Set(places.flatMap((p) => (p.owner ? [p.owner] : [])));
  const row = (p: Place, label: string, extra?: ReactNode, icon: 'folder' | 'drive' = 'folder') => (
    <li key={p.path}>
      <Row
        icon={icon}
        label={label}
        selected={selected === p.path}
        onSelect={() => onSelect(p.path)}
        onOpen={() => onOpen(p.path)}
        opens
      >
        {extra}
      </Row>
    </li>
  );
  const group = (title: string | undefined, list: Place[], render: (p: Place) => ReactNode) =>
    list.length > 0 && (
      <section>
        {title && <h3 className="px-3 pt-3 pb-1 text-[12.5px] font-medium text-subtle-foreground">{title}</h3>}
        <ul>{list.map(render)}</ul>
      </section>
    );
  return (
    <>
      {group(
        undefined,
        places.filter((p) => p.kind === 'library'),
        (p) =>
          row(p, m.picker_library(), <span className="font-mono text-[12.5px] text-subtle-foreground">{p.path}</span>),
      )}
      {group(
        m.picker_group_common(),
        places.filter((p) => p.kind in shortcutLabels),
        (p) => {
          const place = shortcutLabels[p.kind as keyof typeof shortcutLabels]();
          return row(p, owners.size > 1 && p.owner ? m.picker_owned({ place, owner: p.owner }) : place);
        },
      )}
      {group(
        m.picker_group_drives(),
        places.filter((p) => p.kind === 'drive'),
        (p) =>
          row(
            p,
            p.label ? m.picker_drive({ label: p.label, drive: p.path.replace(/\\$/, '') }) : p.path,
            p.freeBytes ? (
              <span className="text-[12.5px] text-subtle-foreground tabular-nums">
                {m.picker_free({ size: formatBytes(p.freeBytes) })}
              </span>
            ) : undefined,
            'drive',
          ),
      )}
    </>
  );
}

/** A row at the top of the listing that names a new folder and makes it. */
function NewFolder({
  parent,
  onMade,
  onCancel,
}: {
  parent: string;
  onMade: (path: string) => void;
  onCancel: () => void;
}) {
  const [name, setName] = useState<string>(m.picker_new_folder());
  const queryClient = useQueryClient();
  const make = $api.useMutation('post', '/admin/browse/folders', {
    onSuccess: async (data) => {
      await invalidatePaths(queryClient, '/admin/browse');
      onMade(data.path);
    },
  });
  return (
    <form
      className="flex flex-col gap-1.5 border-b border-border-soft bg-accent px-3 py-2.5"
      onSubmit={(e) => {
        e.preventDefault();
        make.mutate({ body: { parent, name: name.trim() } });
      }}
    >
      <div className="flex items-center gap-2">
        <Folder size={16} strokeWidth={1.8} aria-hidden className="shrink-0 text-subtle-foreground" />
        <Input
          autoFocus
          aria-label={m.picker_new_folder_name()}
          value={name}
          maxLength={255}
          onChange={(e) => setName(e.target.value)}
          onFocus={(e) => e.target.select()}
          onKeyDown={(e) => e.key === 'Escape' && (e.stopPropagation(), onCancel())}
          className="h-8 flex-1 rounded-md bg-background"
        />
        <Button type="submit" size="sm" disabled={!name.trim() || make.isPending}>
          {m.picker_create()}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          {m.common_cancel()}
        </Button>
      </div>
      {make.isError && (
        <p role="alert" className="text-[13px] text-destructive">
          {errorMessage(make.error)}
        </p>
      )}
    </form>
  );
}

type RowProps = {
  icon: 'folder' | 'file' | 'drive';
  label: string;
  disabled?: boolean;
  selected?: boolean;
  /** A click. */
  onSelect: () => void;
  /** A double click, or a click on the arrow of a row that opens. */
  onOpen: () => void;
  /** Whether the row is a folder to go into, so it gets an arrow for touch screens. */
  opens?: boolean;
  children?: ReactNode;
};

function Row({ icon, label, disabled, selected, onSelect, onOpen, opens, children }: RowProps) {
  const Icon = icon === 'folder' ? Folder : icon === 'drive' ? HardDrive : File;
  return (
    <div
      className={cn(
        'flex items-center border-b border-border-soft hover:bg-accent/50',
        selected && 'bg-accent hover:bg-accent',
      )}
    >
      <Button
        variant="ghost"
        disabled={disabled}
        aria-pressed={selected}
        onClick={onSelect}
        onDoubleClick={onOpen}
        className="h-auto min-w-0 flex-1 justify-start gap-3 rounded-none px-3 py-2 text-left font-normal whitespace-normal text-foreground hover:bg-transparent disabled:text-faint-foreground"
      >
        <Icon size={16} strokeWidth={1.8} aria-hidden className="shrink-0 text-subtle-foreground" />
        <span className="min-w-0 flex-1 truncate">{label}</span>
        {children}
      </Button>
      {opens && (
        <Button
          variant="ghost"
          size="sm"
          aria-label={m.picker_open({ name: label })}
          onClick={onOpen}
          className="mr-1 h-8 w-8 shrink-0 p-0 text-subtle-foreground pointer-coarse:size-tap pointer-coarse:px-0"
        >
          <ChevronRight size={16} aria-hidden />
        </Button>
      )}
    </div>
  );
}
