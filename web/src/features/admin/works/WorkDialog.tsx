import { useQueryClient } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { useState, type FormEvent, type ReactNode } from 'react';
import { $api, errorMessage, type AdminWork } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { ImagesDialog } from '@/features/anime/ImagesDialog';
import { m } from '@/paraglide/messages';
import { EpisodeFiles } from './EpisodeFiles';
import { WorkSongs } from './WorkSongs';

type WorkDialogProps = { work: AdminWork; onClose: () => void };

/** Everything the admin can do to one work. */
export function WorkDialog({ work: w, onClose }: WorkDialogProps) {
  const [images, setImages] = useState(false);
  const [removing, setRemoving] = useState(false);
  return (
    <>
      <Dialog open onOpenChange={(o) => !o && onClose()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{w.title}</DialogTitle>
          </DialogHeader>
          {removing ? (
            <Remove work={w} onBack={() => setRemoving(false)} onDone={onClose} />
          ) : (
            <div className="flex flex-col gap-6">
              <p className="text-[13px] text-subtle-foreground">{m.works_folder({ folder: w.folder })}</p>
              <Rename work={w} />
              <R18 work={w} />
              <Actions work={w} onImages={() => setImages(true)} />
              <EpisodeFiles work={w} />
              <WorkSongs work={w} />
              <div className="flex justify-end border-t border-border-soft pt-5">
                <Button variant="destructive" onClick={() => setRemoving(true)}>
                  {m.works_remove()}
                </Button>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
      <ImagesDialog workId={w.id} open={images} onClose={() => setImages(false)} />
    </>
  );
}

function useRefreshLists() {
  const queryClient = useQueryClient();
  return () =>
    invalidatePaths(queryClient, '/admin/anime', '/anime', '/admin/jobs', '/admin/attention', '/admin/inbox');
}

function Rename({ work: w }: { work: AdminWork }) {
  const [title, setTitle] = useState(w.title);
  // A saved name, or the automatic one put back, shows in the field.
  const [saved, setSaved] = useState(w.title);
  if (w.title !== saved) {
    setSaved(w.title);
    setTitle(w.title);
  }
  const refresh = useRefreshLists();
  const rename = $api.useMutation('put', '/admin/anime/works/{id}/title', { onSuccess: refresh });
  const submit = (e: FormEvent, value: string) => {
    e.preventDefault();
    rename.mutate({ params: { path: { id: w.id } }, body: { title: value } });
  };
  return (
    <form onSubmit={(e) => submit(e, title)} className="flex flex-col gap-2">
      <TextField
        label={m.works_rename_label()}
        value={title}
        maxLength={200}
        onValueChange={setTitle}
        hint={w.customTitle ? m.works_rename_custom() : m.works_rename_hint()}
        error={rename.error ? errorMessage(rename.error) : undefined}
      />
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={rename.isPending || !title.trim() || title.trim() === w.title}>
          {rename.isPending ? m.common_saving() : m.common_save()}
        </Button>
        {w.customTitle && (
          <Button size="sm" variant="ghost" disabled={rename.isPending} onClick={(e) => submit(e, '')}>
            {m.works_rename_auto()}
          </Button>
        )}
        {rename.isSuccess && <span className="self-center text-[13px] text-subtle-foreground">{m.works_saved()}</span>}
      </div>
    </form>
  );
}

function R18({ work: w }: { work: AdminWork }) {
  const refresh = useRefreshLists();
  const [r18, setR18] = useState(w.r18);
  const mark = $api.useMutation('put', '/admin/anime/works/{id}/r18', {
    onSuccess: refresh,
    onError: () => setR18(w.r18),
  });
  return (
    <div className="flex flex-col gap-1">
      <Label className="cursor-pointer gap-2.5 font-normal">
        <Checkbox
          checked={r18}
          disabled={mark.isPending}
          onCheckedChange={(next) => {
            setR18(next);
            mark.mutate({ params: { path: { id: w.id } }, body: { r18: next } });
          }}
        />
        {m.resource_r18()}
      </Label>
      <p className="pl-[26px] text-[13px] text-subtle-foreground">
        {mark.error ? errorMessage(mark.error) : m.resource_r18_hint()}
      </p>
    </div>
  );
}

function Actions({ work: w, onImages }: { work: AdminWork; onImages: () => void }) {
  const refresh = useRefreshLists();
  const params = { params: { path: { id: w.id } } };
  const reread = $api.useMutation('post', '/admin/anime/works/{id}/refresh', { onSuccess: refresh });
  const analyze = $api.useMutation('post', '/admin/anime/works/{id}/analyze', { onSuccess: refresh });
  const forget = $api.useMutation('post', '/admin/anime/works/{id}/forget-missing', { onSuccess: refresh });
  const failed = reread.error ?? analyze.error ?? forget.error;
  return (
    <div className="flex flex-col gap-3">
      <Row
        label={m.works_refresh()}
        hint={reread.isSuccess ? m.works_refresh_done() : m.works_refresh_hint()}
        busy={reread.isPending}
        onClick={() => reread.mutate(params)}
      />
      <Row
        label={m.works_analyze()}
        hint={
          analyze.isSuccess ? (
            m.works_analyze_queued()
          ) : (
            <>
              {m.works_analyze_hint()}
              <InfoTip>{m.works_analyze_more()}</InfoTip>
            </>
          )
        }
        busy={analyze.isPending}
        onClick={() => analyze.mutate(params)}
      />
      <Row label={m.work_images_title()} hint={m.works_images_hint()} onClick={onImages} />
      {w.missing > 0 && (
        <Row
          label={m.works_forget_missing()}
          hint={
            forget.data
              ? m.works_forget_missing_done({ count: forget.data.episodes })
              : m.works_forget_missing_hint({ count: w.missing })
          }
          busy={forget.isPending || forget.isSuccess}
          onClick={() => forget.mutate(params)}
        />
      )}
      {failed && <p className="text-[13px] text-destructive">{errorMessage(failed)}</p>}
    </div>
  );
}

type RowProps = { label: string; hint: ReactNode; busy?: boolean; onClick: () => void };

function Row({ label, hint, busy, onClick }: RowProps) {
  return (
    <div className="flex items-center gap-4">
      <span className="flex-1 text-[13px] text-muted-foreground">{hint}</span>
      <Button size="sm" variant="outline" disabled={busy} onClick={onClick} className="w-32">
        {label}
      </Button>
    </div>
  );
}

type RemoveProps = { work: AdminWork; onBack: () => void; onDone: () => void };

function Remove({ work: w, onBack, onDone }: RemoveProps) {
  const [deleteFiles, setDeleteFiles] = useState(false);
  const refresh = useRefreshLists();
  const remove = $api.useMutation('delete', '/admin/anime/works/{id}', {
    onSuccess: async () => {
      await refresh();
      onDone();
    },
  });
  return (
    <div className="flex flex-col gap-5">
      <p>{m.works_remove_explain()}</p>
      <Label className="cursor-pointer gap-2.5 font-normal">
        <Checkbox checked={deleteFiles} onCheckedChange={setDeleteFiles} />
        {m.works_remove_files({ folder: w.folder })}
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
          onClick={() => remove.mutate({ params: { path: { id: w.id }, query: { deleteFiles } } })}
        >
          {deleteFiles ? m.works_remove_with_files() : m.works_remove_confirm()}
        </Button>
      </div>
    </div>
  );
}
