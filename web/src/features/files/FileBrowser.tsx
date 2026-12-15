import { Fragment, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { ChevronRight, Download, Ellipsis, File, Folder, FolderPlus, Lock, Trash2 } from 'lucide-react';
import { $api, api, errorMessage, type FileEntry, type FileItem } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { cn } from 'cn';
import { formatBytes, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { ConfirmDialog, NameDialog } from './dialogs';
import { MoveDialog } from './MoveDialog';
import { TrashDialog } from './TrashDialog';
import { ItemLink, tagLabel } from './items';

/** What a row's menu has open. */
type Open =
  | { kind: 'new' }
  | { kind: 'rename' | 'move' | 'trash' | 'untag'; entry: FileEntry }
  | { kind: 'trashList' }
  | undefined;

/** The path's folders from the library down, each with its own path. */
function crumbs(path: string) {
  const names = path ? path.split('/') : [];
  return names.map((name, i) => ({ name, path: names.slice(0, i + 1).join('/') }));
}

/** Changes made here go stale everywhere that shows the library or its items. */
export function useFilesChanged() {
  const queryClient = useQueryClient();
  return () => invalidatePaths(queryClient, '/files', '/me/files', '/resources', '/admin/inbox');
}

/**
 * A friend's own folder, where their uploads are, and what their roles let
 * them do in it. Without it, the browser is the admin's, over the whole
 * library.
 */
export type Own = { organize: boolean; trash: boolean };

/**
 * The library as cloud storage: one folder of it at a time, as it is on disk.
 * Folders are made, renamed, moved and put in the trash here; a folder can
 * be tagged as an item of a category where it is.
 */
export function FileBrowser({ dir, own }: { dir: string; own?: Own }) {
  const listing = $api.useQuery('get', own ? '/me/files' : '/files', { params: { query: { path: dir } } });
  const [open, setOpen] = useState<Open>();
  const changed = useFilesChanged();
  const close = () => setOpen(undefined);
  const data = listing.data;

  return (
    <section aria-labelledby="files-title" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <h2 id="files-title" className="sr-only">
          {m.files_title()}
        </h2>
        <nav aria-label={m.files_path()} className="flex min-w-0 flex-1 flex-wrap items-center gap-0.5 text-lg">
          <CrumbLink path="" label={own ? m.files_own_title() : m.files_title()} current={dir === ''} />
          {crumbs(dir).map((c, i, list) => (
            <Fragment key={c.path}>
              <ChevronRight size={16} aria-hidden className="shrink-0 text-faint-foreground" />
              <CrumbLink path={c.path} label={c.name} current={i === list.length - 1} />
            </Fragment>
          ))}
        </nav>
        {(!own || own.organize) && (
          <Button variant="outline" size="sm" disabled={!data || data.closed} onClick={() => setOpen({ kind: 'new' })}>
            <FolderPlus size={15} aria-hidden />
            {m.files_new_folder()}
          </Button>
        )}
        {!own && (
          <Button variant="ghost" size="sm" onClick={() => setOpen({ kind: 'trashList' })}>
            <Trash2 size={15} aria-hidden />
            {m.files_trash()}
          </Button>
        )}
      </div>

      {data?.inside && (
        <p className="rounded-lg border border-border-soft bg-muted px-4 py-3 text-[14px] text-muted-foreground">
          {insideText[data.inside.tag]()}{' '}
          <ItemLink item={data.inside} className="text-primary underline underline-offset-4" />
        </p>
      )}

      <div className="overflow-hidden rounded-xl border border-border-soft bg-card">
        {listing.isPending && <p className="p-4 text-subtle-foreground">{m.common_loading()}</p>}
        {listing.isError && (
          <p role="alert" className="p-4 text-destructive">
            {errorMessage(listing.error)}
          </p>
        )}
        {data && data.entries.length === 0 && (
          <p className="p-4 text-subtle-foreground">{own && dir === '' ? m.files_own_empty() : m.files_empty()}</p>
        )}
        {data && data.entries.length > 0 && (
          <ul className="divide-y divide-border-soft">
            {data.entries.map((e) => (
              <li key={e.path} className="flex items-center gap-3 px-3 py-2 sm:px-4">
                <EntryName entry={e} own={!!own} />
                {e.tag && <Badge variant="secondary">{tagLabel(e.tag)}</Badge>}
                {e.locked && (
                  <Lock size={14} aria-label={m.files_locked()} className="shrink-0 text-faint-foreground" />
                )}
                <span className="hidden w-20 shrink-0 text-right text-[13px] text-subtle-foreground tabular-nums sm:block">
                  {e.dir ? '' : formatBytes(e.size)}
                </span>
                <span className="hidden w-32 shrink-0 text-right text-[13px] text-subtle-foreground md:block">
                  {formatWhen(e.modified)}
                </span>
                <EntryMenu entry={e} closed={data.closed} own={own} onOpen={(kind) => setOpen({ kind, entry: e })} />
              </li>
            ))}
          </ul>
        )}
      </div>

      {open?.kind === 'new' && (
        <NameDialog
          title={m.files_new_folder()}
          initial=""
          onClose={close}
          run={(name) => api.POST(own ? '/me/files/folders' : '/files/folders', { body: { parent: dir, name } })}
          onDone={changed}
        />
      )}
      {open?.kind === 'rename' && (
        <NameDialog
          title={m.files_rename_title({ name: open.entry.name })}
          initial={open.entry.name}
          onClose={close}
          run={(name) =>
            api.POST(own ? '/me/files/rename' : '/files/rename', { body: { path: open.entry.path, name } })
          }
          onDone={changed}
        />
      )}
      {open?.kind === 'move' && <MoveDialog entry={open.entry} from={dir} own={!!own} onClose={close} />}
      {open?.kind === 'trash' && (
        <ConfirmDialog
          title={m.files_trash_confirm({ name: open.entry.name })}
          explain={
            open.entry.tag ? m.files_trash_tagged() : open.entry.holds ? m.files_trash_holds() : m.files_trash_explain()
          }
          action={m.files_trash_one()}
          onClose={close}
          onDone={changed}
          run={() => api.POST(own ? '/me/files/trash' : '/files/trash', { body: { paths: [open.entry.path] } })}
        />
      )}
      {open?.kind === 'untag' && (
        <ConfirmDialog
          title={m.files_untag_confirm({ name: open.entry.name })}
          explain={open.entry.tag === 'music' ? m.files_untag_explain_music() : m.files_untag_explain()}
          action={m.files_untag()}
          onClose={close}
          onDone={changed}
          run={() => api.POST('/files/untag', { body: { path: open.entry.path } })}
        />
      )}
      {open?.kind === 'trashList' && <TrashDialog onClose={close} />}
    </section>
  );
}

function CrumbLink({ path, label, current }: { path: string; label: string; current: boolean }) {
  return (
    <Link
      to="/"
      search={path ? { dir: path } : {}}
      aria-current={current ? 'page' : undefined}
      className={cn(
        'truncate rounded-md px-1.5 py-0.5 font-semibold transition-colors hover:bg-accent',
        !current && 'text-subtle-foreground',
      )}
    >
      {label}
    </Link>
  );
}

/** A folder opens in the browser; a file is saved. */
function EntryName({ entry, own }: { entry: FileEntry; own: boolean }) {
  const inner = (
    <>
      {entry.dir ? (
        <Folder size={18} aria-hidden className="shrink-0 text-subtle-foreground" />
      ) : (
        <File size={18} aria-hidden className="shrink-0 text-faint-foreground" />
      )}
      <span className="truncate">{entry.name}</span>
    </>
  );
  const className = 'flex min-w-0 flex-1 items-center gap-2.5 py-1 hover:underline pointer-coarse:min-h-tap';
  return entry.dir ? (
    <Link to="/" search={{ dir: entry.path }} className={className}>
      {inner}
    </Link>
  ) : (
    <a href={downloadURL(entry.path, own)} download className={className}>
      {inner}
    </a>
  );
}

export function downloadURL(path: string, own: boolean) {
  return `/api/${own ? 'me/files' : 'files'}/download?${new URLSearchParams({ path })}`;
}

type EntryMenuProps = {
  entry: FileEntry;
  /** The folder it is in takes nothing new: nothing can be tagged in it either. */
  closed: boolean;
  own: Own | undefined;
  onOpen: (kind: 'rename' | 'move' | 'trash' | 'untag') => void;
};

const insideText = {
  anime: m.files_inside_anime,
  manga: m.files_inside_manga,
  music: m.files_inside_music,
  general: m.files_inside_general,
} satisfies Record<FileItem['tag'], () => string>;

function EntryMenu({ entry, closed, own, onOpen }: EntryMenuProps) {
  const changed = useFilesChanged();
  const tag = $api.useMutation('post', '/files/tag', { onSuccess: changed });
  const canTag = !own && entry.dir && !entry.tag && !entry.locked && !closed;
  const organize = !entry.locked && (!own || own.organize);
  const trash = !entry.locked && (!own || own.trash);
  return (
    <DropdownMenu onOpenChange={(o) => o && tag.reset()}>
      <DropdownMenuTrigger
        aria-label={m.common_action_for({ action: m.files_menu(), name: entry.name })}
        className="grid size-8 shrink-0 cursor-pointer place-items-center rounded-full text-subtle-foreground hover:bg-accent pointer-coarse:size-tap"
      >
        <Ellipsis size={18} />
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        {entry.tag && entry.itemId && (
          <DropdownMenuItem render={<ItemLink item={{ tag: entry.tag, id: entry.itemId, path: entry.path }} />} />
        )}
        {!entry.dir && (
          <DropdownMenuItem render={<a href={downloadURL(entry.path, !!own)} download />}>
            <Download />
            {m.files_download()}
          </DropdownMenuItem>
        )}
        {canTag && (
          <DropdownMenuItem render={<Link to="/admin/anime/import" search={{ here: entry.path }} />}>
            {m.files_tag_anime()}
          </DropdownMenuItem>
        )}
        {canTag && (
          <DropdownMenuItem render={<Link to="/admin/manga/import" search={{ here: entry.path }} />}>
            {m.files_tag_manga()}
          </DropdownMenuItem>
        )}
        {canTag && (
          <DropdownMenuItem
            closeOnClick={false}
            disabled={tag.isPending}
            onClick={() => tag.mutate({ body: { path: entry.path, tag: 'general' } })}
          >
            {m.files_tag_general()}
          </DropdownMenuItem>
        )}
        {canTag && (
          <DropdownMenuItem
            closeOnClick={false}
            disabled={tag.isPending}
            onClick={() => tag.mutate({ body: { path: entry.path, tag: 'music' } })}
          >
            {m.files_tag_music()}
          </DropdownMenuItem>
        )}
        {!own && (entry.tag === 'general' || entry.tag === 'music') && (
          <DropdownMenuItem onClick={() => onOpen('untag')}>{m.files_untag()}</DropdownMenuItem>
        )}
        {organize && (
          <>
            <DropdownMenuItem onClick={() => onOpen('rename')}>{m.files_rename()}</DropdownMenuItem>
            <DropdownMenuItem onClick={() => onOpen('move')}>{m.files_move()}</DropdownMenuItem>
          </>
        )}
        {trash && <DropdownMenuItem onClick={() => onOpen('trash')}>{m.files_trash_one()}</DropdownMenuItem>}
        {entry.locked && !closed && (
          <p className="max-w-[240px] px-3 py-1.5 text-[13px] text-subtle-foreground">{m.files_locked_hint()}</p>
        )}
        {tag.error && <p className="px-3 py-1.5 text-[13px] text-destructive">{errorMessage(tag.error)}</p>}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
