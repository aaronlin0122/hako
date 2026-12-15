import { cn } from 'cn';
import { pageFrame } from '@/components/ui/page';
import { BackLink } from '@/components/ui/back-link';
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useTitle } from '@/components/ui/use-title';
import { useNavigate } from '@tanstack/react-router';
import { useRef, useState } from 'react';
import { useArmed } from '@/lib/use-armed';
import { $api, errorMessage, failureMessage, type Failure, type ResourceDetail, type User } from '@/api/client';
import { canUse } from '@/features/auth/guard';
import { useBlurR18 } from '@/features/auth/blur';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { formatBytes, formatWhen } from '@/lib/format';
import { Cover, coverURL } from './Cover';
import { FileUploader } from './FileUploader';
import { Description, FactTable, FileList, ZipLink } from './ResourceInfo';
import { ResourceForm } from './ResourceForm';
import { PublicPanel } from '@/features/shares/PublicPanel';
import { ShareDialog } from '@/features/shares/ShareDialog';
import { sharePaths } from '@/features/shares/ShareTable';
import { m } from '@/paraglide/messages';

const detailQuery = (id: number) => $api.queryOptions('get', '/resources/{id}', { params: { path: { id } } });

/** One resource: cover, facts, downloads, and for its uploader the files and status. */
export function ResourcePage({ id, user, reading }: { id: number; user: User; reading: number | undefined }) {
  const { data: r } = useSuspenseQuery(detailQuery(id));
  useTitle(r.title);
  const [sharing, setSharing] = useState(false);
  const [editing, setEditing] = useState(false);
  const [uploading, setUploading] = useState(false);
  const base = `/api/resources/${r.id}`;
  // The lock screen and the system's media controls show no blurred cover.
  const blur = useBlurR18(r.r18);

  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-8 pt-6 pb-24 md:pt-8')}>
      {/* A draft or one waiting for review is listed only among the uploader's own. */}
      {r.status !== 'published' && user.role !== 'admin' ? (
        <BackLink to="/resources/mine">{m.mine_title()}</BackLink>
      ) : r.manga ? (
        <BackLink to="/manga">{m.nav_manga()}</BackLink>
      ) : canUse(user, 'resources') ? (
        <BackLink to="/resources">{m.back_to_resources()}</BackLink>
      ) : (
        <BackLink to="/resources/mine">{m.mine_title()}</BackLink>
      )}
      <StatusNote r={r} admin={user.role === 'admin'} />
      <div className="grid grid-cols-1 gap-8 md:grid-cols-[minmax(0,440px)_minmax(0,1fr)]">
        <div className="flex flex-col gap-2">
          <Cover
            src={coverURL(r, 'full')}
            category={r.category}
            r18={r.r18}
            // Without a picture, a phone gets a strip rather than a screenful of placeholder.
            className={cn('rounded-2xl shadow-card', !r.hasCover && 'max-md:aspect-[16/4]')}
          />
          {r.canEdit && <CoverPicker id={r.id} />}
        </div>
        <div className="flex flex-col gap-6">
          <h1
            id={titleId}
            tabIndex={-1}
            className="text-[28px] leading-tight font-bold tracking-tight break-words outline-none md:text-[34px]"
          >
            {r.title}
          </h1>
          <FactTable
            rows={[
              [m.fact_size(), formatBytes(r.sizeBytes)],
              [m.fact_files(), m.fact_files_count({ count: r.fileCount })],
              [m.fact_downloads(), m.fact_downloads_count({ count: r.downloads })],
              [m.fact_uploader(), r.creatorName],
              [m.fact_added(), formatWhen(r.publishedAt ?? r.createdAt)],
            ]}
          />
          <div className="flex flex-wrap gap-2">
            <ZipLink href={`${base}/zip`} disabled={!r.canDownload || r.fileCount === 0} />
            {r.canShare && (
              <Button variant="outline" onClick={() => setSharing(true)}>
                {m.share_create_title()}
              </Button>
            )}
            {r.canEdit && (
              <Button variant="ghost" onClick={() => setEditing(true)}>
                {m.common_edit()}
              </Button>
            )}
            {r.canDelete && <DeleteButton r={r} />}
          </div>
          {/* Published, only the admin at home may edit it, and only there decide this. */}
          {user.role === 'admin' && r.canEdit && r.status === 'published' && !r.manga && <ResourcePublic r={r} />}
          <Description text={r.description} />
        </div>
      </div>

      <FileList
        files={r.files}
        href={(f) => `${base}/files/${f.id}`}
        album={{ title: r.title, cover: blur ? undefined : coverURL(r, 'full') }}
        reading={reading}
        isBook={r.category === 'book'}
        canDownload={r.canDownload}
        r18={r.r18}
        actions={r.canEditFiles ? (f) => <RemoveFile resourceId={r.id} fileId={f.id} /> : undefined}
      />
      {r.canEditFiles && (
        <FileUploader resourceId={r.id} existing={r.files} unfinished={r.unfinished} onBusy={setUploading} />
      )}
      {r.status === 'draft' && <SubmitBar r={r} user={user} uploading={uploading} />}

      {r.canShare && (
        <ShareDialog
          target={{ kind: 'resource', id: r.id }}
          title={r.title}
          open={sharing}
          onClose={() => setSharing(false)}
        />
      )}
      <Dialog open={editing} onOpenChange={setEditing}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{m.common_edit()}</DialogTitle>
          </DialogHeader>
          {editing && <EditForm r={r} user={user} onDone={() => setEditing(false)} />}
        </DialogContent>
      </Dialog>
    </main>
  );
}

const statusNoteId = 'resource-status';
const titleId = 'resource-title';
// What a resource being reviewed is counted in besides the lists.
const reviewPaths = ['/resources', '/admin/reviews', '/admin/attention'];

function StatusNote({ r, admin }: { r: ResourceDetail; admin: boolean }) {
  const text = {
    draft: m.resource_note_draft({ button: admin ? m.resource_publish() : m.resource_submit() }),
    pending: r.manga ? m.resource_note_pending_manga() : m.resource_note_pending(),
    rejected: r.rejectReason
      ? m.resource_note_rejected_because({ reason: r.rejectReason })
      : m.resource_note_rejected(),
    published: '',
  }[r.status];
  if (!text) return null;
  return (
    <p
      id={statusNoteId}
      tabIndex={-1}
      className="rounded-xl border border-primary/30 bg-primary/10 px-4 py-3 outline-none"
    >
      {text}
    </p>
  );
}

function SubmitBar({ r, user, uploading }: { r: ResourceDetail; user: User; uploading: boolean }) {
  const queryClient = useQueryClient();
  const submit = $api.useMutation('post', '/resources/{id}/submit', {
    onSuccess: (detail) => {
      queryClient.setQueryData(detailQuery(r.id).queryKey, detail);
      void invalidatePaths(queryClient, ...reviewPaths);
      // The button goes with the draft: keyboard focus moves to what the page
      // now says, or, published with nothing to say, to its title.
      requestAnimationFrame(() => (document.getElementById(statusNoteId) ?? document.getElementById(titleId))?.focus());
    },
  });
  const admin = user.role === 'admin';
  return (
    <div className="flex flex-wrap items-center gap-4 border-t border-border pt-5">
      <span className="flex-1 text-muted-foreground">
        {uploading
          ? m.resource_submit_wait_upload()
          : admin
            ? m.resource_submit_admin_note()
            : m.resource_submit_friend_note()}
      </span>
      {submit.isError && (
        <span role="alert" className="text-destructive">
          {errorMessage(submit.error)}
        </span>
      )}
      <Button
        // Submitting locks the files, so whatever is still being sent would fail.
        disabled={submit.isPending || uploading || r.fileCount === 0}
        onClick={() => submit.mutate({ params: { path: { id: r.id } } })}
      >
        {admin ? m.resource_publish() : m.resource_submit()}
      </Button>
    </div>
  );
}

function EditForm({ r, user, onDone }: { r: ResourceDetail; user: User; onDone: () => void }) {
  const queryClient = useQueryClient();
  const update = $api.useMutation('put', '/resources/{id}');
  return (
    <ResourceForm
      initial={{ title: r.title, category: r.category, description: r.description, note: r.note, r18: r.r18 }}
      manga={r.manga}
      withNote={user.role !== 'admin'}
      submitLabel={m.common_save()}
      pendingLabel={m.common_saving()}
      onCancel={onDone}
      onSubmit={async (fields) => {
        const detail = await update.mutateAsync({ params: { path: { id: r.id } }, body: fields });
        queryClient.setQueryData(detailQuery(r.id).queryKey, detail);
        void invalidatePaths(queryClient, ...reviewPaths);
        onDone();
      }}
    />
  );
}

function DeleteButton({ r }: { r: ResourceDetail }) {
  const [confirming, setConfirming] = useArmed<true>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const remove = $api.useMutation('delete', '/resources/{id}', {
    onSuccess: async () => {
      queryClient.removeQueries({ queryKey: detailQuery(r.id).queryKey });
      await invalidatePaths(queryClient, ...reviewPaths);
      await navigate({ to: r.status === 'published' ? '/resources' : '/resources/mine' });
    },
  });
  return (
    <>
      <Button
        variant="destructive"
        disabled={remove.isPending}
        onClick={() => (confirming ? remove.mutate({ params: { path: { id: r.id } } }) : setConfirming(true))}
        onBlur={() => setConfirming(undefined)}
      >
        {confirming ? m.common_confirm_delete() : m.common_delete()}
      </Button>
      {remove.isError && (
        <span role="alert" className="self-center text-destructive">
          {errorMessage(remove.error)}
        </span>
      )}
    </>
  );
}

/** Removes one file on a second tap, as DeleteButton does: it sits next to 下載. */
function RemoveFile({ resourceId, fileId }: { resourceId: number; fileId: number }) {
  const [confirming, setConfirming] = useArmed<true>();
  const queryClient = useQueryClient();
  const remove = $api.useMutation('delete', '/resources/{id}/files/{fileId}', {
    onSettled: () => invalidatePaths(queryClient, '/resources'),
  });
  return (
    <>
      {remove.isError && (
        <span role="alert" className="text-destructive">
          {errorMessage(remove.error)}
        </span>
      )}
      <Button
        size="sm"
        variant="destructive"
        disabled={remove.isPending}
        onClick={() =>
          confirming ? remove.mutate({ params: { path: { id: resourceId, fileId } } }) : setConfirming(true)
        }
        onBlur={() => setConfirming(undefined)}
      >
        {confirming ? m.common_confirm_delete() : m.common_delete()}
      </Button>
    </>
  );
}

function CoverPicker({ id }: { id: number }) {
  const input = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const set = useMutation({
    mutationFn: async (file: File) => {
      const res = await fetch(`/api/resources/${id}/cover`, { method: 'PUT', body: file });
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as Partial<Failure>;
        throw new Error(
          typeof body.code === 'string'
            ? failureMessage({ code: body.code, params: body.params })
            : m.upload_failed_status({ status: res.status }),
        );
      }
    },
    onSuccess: () => invalidatePaths(queryClient, '/resources'),
  });
  return (
    <div className="flex items-center gap-3">
      <Button size="sm" variant="ghost" disabled={set.isPending} onClick={() => input.current?.click()}>
        {set.isPending ? m.cover_uploading() : m.cover_change()}
      </Button>
      <input
        ref={input}
        type="file"
        accept="image/jpeg,image/png,image/webp"
        hidden
        onChange={(e) => {
          const file = e.target.files?.[0];
          if (file) set.mutate(file);
          e.target.value = '';
        }}
      />
      {set.isError && (
        <span role="alert" className="text-[13px] text-destructive">
          {errorMessage(set.error)}
        </span>
      )}
    </div>
  );
}

/** Whether a published resource is public, for the admin to change. */
function ResourcePublic({ r }: { r: ResourceDetail }) {
  const queryClient = useQueryClient();
  const set = $api.useMutation('put', '/resources/{id}/public', {
    onSuccess: () => invalidatePaths(queryClient, ...sharePaths),
  });
  return (
    <PublicPanel
      isPublic={r.public}
      token={r.publicToken}
      pending={set.isPending}
      error={set.error}
      onChange={(next) => set.mutate({ params: { path: { id: r.id } }, body: { public: next.public } })}
    />
  );
}
