import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { $api, errorMessage, failureMessage, type AdminManga, type Failure, type MangaVolume } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { TextField } from '@/components/ui/text-field';
import { Textarea } from '@/components/ui/textarea';
import { volumeLabel } from '@/features/manga/volume';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

type MangaDialogProps = { series: AdminManga; onClose: () => void };

function useRefreshLists() {
  const queryClient = useQueryClient();
  return () =>
    invalidatePaths(queryClient, '/admin/manga', '/manga', '/admin/jobs', '/admin/attention', '/admin/inbox');
}

/** Everything the admin can do to one series and its volumes. */
export function MangaDialog({ series: s, onClose }: MangaDialogProps) {
  const [removing, setRemoving] = useState(false);
  // Kept here: saving reloads the details, which starts the form afresh.
  const [saved, setSaved] = useState(false);
  const detail = useQuery({
    ...$api.queryOptions('get', '/manga/series/{id}', { params: { path: { id: s.id } } }),
    // Pages being made show as made, or failed, without opening it again.
    refetchInterval: (q) => (q.state.data?.volumes.some((v) => v.view === 'pending') ? 3000 : false),
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[640px]">
        <DialogHeader>
          <DialogTitle>{s.title}</DialogTitle>
        </DialogHeader>
        {removing ? (
          <Remove series={s} onBack={() => setRemoving(false)} onDone={onClose} />
        ) : (
          <div className="flex flex-col gap-6">
            {detail.isPending && <p className="text-subtle-foreground">{m.common_loading()}</p>}
            {detail.error && <p className="text-destructive">{errorMessage(detail.error)}</p>}
            {detail.data && (
              <>
                <Edit
                  id={s.id}
                  saved={detail.data}
                  key={`${detail.data.title}|${detail.data.summary}|${detail.data.authors}|${detail.data.r18}`}
                  justSaved={saved}
                  onSaved={setSaved}
                />
                {s.bangumiId > 0 && <Refresh id={s.id} />}
                <Volumes volumes={detail.data.volumes} />
              </>
            )}
            <div className="flex justify-end border-t border-border-soft pt-5">
              <Button variant="destructive" onClick={() => setRemoving(true)}>
                {m.works_remove()}
              </Button>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

type EditProps = {
  id: number;
  saved: { title: string; authors: string; summary: string; r18: boolean };
  /** Saved, and not changed since. */
  justSaved: boolean;
  onSaved: (saved: boolean) => void;
};

/** The series' name, authors, summary and R18 mark, starting from what is saved now. */
function Edit({ id, saved, justSaved, onSaved }: EditProps) {
  const [title, setTitle] = useState(saved.title);
  const [authors, setAuthors] = useState(saved.authors);
  const [summary, setSummary] = useState(saved.summary);
  const [r18, setR18] = useState(saved.r18);
  const refresh = useRefreshLists();
  const save = $api.useMutation('put', '/admin/manga/{id}', {
    onSuccess: () => {
      onSaved(true);
      return refresh();
    },
  });
  // Any change makes what is shown no longer what was saved.
  const edited =
    <T,>(set: (value: T) => void) =>
    (value: T) => {
      set(value);
      onSaved(false);
    };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate({
      params: { path: { id } },
      body: { title: title.trim(), authors: authors.trim(), summary, r18 },
    });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <TextField label={m.manga_manage_name()} value={title} maxLength={200} onValueChange={edited(setTitle)} />
      <TextField label={m.manga_manage_authors()} value={authors} maxLength={200} onValueChange={edited(setAuthors)} />
      <div className="flex flex-col gap-2">
        <Label htmlFor="manga-summary">{m.manga_manage_summary()}</Label>
        <Textarea
          id="manga-summary"
          value={summary}
          maxLength={5000}
          rows={4}
          onChange={(e) => edited(setSummary)(e.target.value)}
        />
      </div>
      <div className="flex flex-col gap-1">
        <Label className="cursor-pointer gap-2.5 font-normal">
          <Checkbox checked={r18} onCheckedChange={edited(setR18)} />
          {m.resource_r18()}
        </Label>
        <p className="pl-[26px] text-[13px] text-subtle-foreground">{m.resource_r18_hint()}</p>
      </div>
      {save.error && <p className="text-[13px] text-destructive">{errorMessage(save.error)}</p>}
      <div className="flex items-center gap-2">
        <Button type="submit" size="sm" disabled={save.isPending || !title.trim()}>
          {save.isPending ? m.common_saving() : m.common_save()}
        </Button>
        {justSaved && <span className="text-[13px] text-subtle-foreground">{m.works_saved()}</span>}
      </div>
    </form>
  );
}

function Refresh({ id }: { id: number }) {
  const refresh = useRefreshLists();
  const reread = $api.useMutation('post', '/admin/manga/{id}/refresh', { onSuccess: refresh });
  return (
    <div className="flex items-center gap-4">
      <span className="flex-1 text-[13px] text-muted-foreground">
        {reread.error
          ? errorMessage(reread.error)
          : reread.isSuccess
            ? m.manga_manage_refresh_done()
            : m.manga_manage_refresh_hint()}
      </span>
      <Button
        size="sm"
        variant="outline"
        disabled={reread.isPending}
        onClick={() => reread.mutate({ params: { path: { id } } })}
        className="w-32"
      >
        {m.works_refresh()}
      </Button>
    </div>
  );
}

/** Each volume: which it is, whether its pages are made, and to make them again or take it out. */
function Volumes({ volumes }: { volumes: MangaVolume[] }) {
  return (
    <section className="flex flex-col gap-2">
      <h3 className="font-medium">{m.manga_volume_list()}</h3>
      <ul className="flex max-h-[320px] flex-col overflow-y-auto rounded-lg border border-border-soft">
        {volumes.map((v) => (
          <VolumeRow key={v.id} volume={v} />
        ))}
      </ul>
      <p className="text-[13px] text-subtle-foreground">{m.manga_import_number_hint()}</p>
    </section>
  );
}

function VolumeRow({ volume: v }: { volume: MangaVolume }) {
  const refresh = useRefreshLists();
  const [number, setNumber] = useState(v.number > 0 ? String(v.number) : '');
  const [removing, setRemoving] = useState(false);
  const params = { params: { path: { id: v.id } } };
  const renumber = $api.useMutation('put', '/admin/manga/volumes/{id}/number', { onSuccess: refresh });
  const rebuild = $api.useMutation('post', '/admin/manga/volumes/{id}/rebuild', { onSuccess: refresh });
  const remove = $api.useMutation('delete', '/admin/manga/volumes/{id}', { onSuccess: refresh });
  const failed = renumber.error ?? rebuild.error ?? remove.error;
  const typed = number.trim() ? Number(number) : 0;
  const valid = typed >= 0 && typed <= 999;
  // Saved on Enter, on leaving the field, or with its button: the iPhone's
  // number pad has no Enter, and closing the dialog does not leave it.
  const unsaved = valid && typed !== v.number;
  const saveNumber = () => {
    if (unsaved && !renumber.isPending) renumber.mutate({ ...params, body: { number: typed } });
  };
  const state =
    v.view === 'ready'
      ? m.manga_pages({ count: v.pages })
      : v.view === 'pending'
        ? m.manga_view_pending()
        : m.manga_view_failed({
            reason: failureMessage({ code: (v.viewError || 'comic_unreadable') as Failure['code'] }),
          });
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1.5 border-b border-border-soft px-3 py-2 last:border-b-0">
      <Input
        inputMode="decimal"
        aria-label={m.manga_import_volume_of({ name: v.name })}
        value={number}
        placeholder="—"
        onChange={(e) => setNumber(e.target.value)}
        onBlur={saveNumber}
        onKeyDown={(e) => e.key === 'Enter' && saveNumber()}
        aria-invalid={!valid}
        className="h-8 w-16 rounded-md bg-background px-2 tabular-nums"
      />
      {unsaved && (
        <Button size="sm" variant="outline" disabled={renumber.isPending} onClick={saveNumber}>
          {m.common_save()}
        </Button>
      )}
      <span className="flex min-w-0 flex-1 flex-col max-sm:basis-full max-sm:order-first">
        <span className="truncate text-[13px]">{v.number > 0 ? volumeLabel(v) : v.name}</span>
        <span className="truncate text-[12px] text-subtle-foreground">
          {[v.name, formatBytes(v.sizeBytes), state].join(m.common_title_separator())}
        </span>
        {!valid && <span className="text-[12px] text-destructive">{m.manga_bad_volume_number()}</span>}
        {failed && <span className="text-[12px] text-destructive">{errorMessage(failed)}</span>}
      </span>
      {removing ? (
        <span className="flex gap-1">
          <Button size="sm" variant="ghost" onClick={() => setRemoving(false)}>
            {m.common_cancel()}
          </Button>
          <Button
            size="sm"
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => remove.mutate({ params: { path: { id: v.id }, query: { deleteFiles: true } } })}
          >
            {m.manga_manage_remove_volume_confirm()}
          </Button>
        </span>
      ) : (
        <span className="flex gap-1">
          <Button
            size="sm"
            variant="ghost"
            disabled={rebuild.isPending || v.view === 'pending'}
            onClick={() => rebuild.mutate(params)}
          >
            {m.manga_manage_rebuild()}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setRemoving(true)}>
            {m.manga_manage_remove_volume()}
          </Button>
        </span>
      )}
    </li>
  );
}

type RemoveProps = { series: AdminManga; onBack: () => void; onDone: () => void };

function Remove({ series: s, onBack, onDone }: RemoveProps) {
  const [deleteFiles, setDeleteFiles] = useState(false);
  const refresh = useRefreshLists();
  const remove = $api.useMutation('delete', '/admin/manga/{id}', {
    onSuccess: async () => {
      await refresh();
      onDone();
    },
  });
  return (
    <div className="flex flex-col gap-5">
      <p>{m.manga_manage_remove_explain()}</p>
      <Label className="cursor-pointer gap-2.5 font-normal">
        <Checkbox checked={deleteFiles} onCheckedChange={setDeleteFiles} />
        {m.manga_manage_remove_files()}
      </Label>
      {deleteFiles && <p className="text-[13px] text-destructive">{m.works_remove_files_warning()}</p>}
      {remove.error && <p className="text-[13px] text-destructive">{errorMessage(remove.error)}</p>}
      <div className="flex justify-end gap-2">
        {/* Focus here: the button that opened this view is gone. */}
        <Button variant="ghost" autoFocus onClick={onBack}>
          {m.common_back()}
        </Button>
        <Button
          variant="destructive"
          disabled={remove.isPending}
          onClick={() => remove.mutate({ params: { path: { id: s.id }, query: { deleteFiles } } })}
        >
          {deleteFiles ? m.works_remove_with_files() : m.works_remove_confirm()}
        </Button>
      </div>
    </div>
  );
}
