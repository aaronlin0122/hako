import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useRef, useState } from 'react';
import { $api, errorMessage, type ResourceDetail, type User } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { formatBytes, formatWhen } from '@/lib/format';
import { Cover, coverURL } from './Cover';
import { FileUploader } from './FileUploader';
import { Description, Facts, FileList, ZipLink } from './ResourceInfo';
import { ResourceForm } from './ResourceForm';
import { ShareDialog } from './ShareDialog';

const detailQuery = (id: number) => $api.queryOptions('get', '/resources/{id}', { params: { path: { id } } });

/** One resource: cover, facts, downloads, and for its uploader the files and status. */
export function ResourcePage({ id, user }: { id: number; user: User }) {
  const { data: r } = useSuspenseQuery(detailQuery(id));
  const [sharing, setSharing] = useState(false);
  const [editing, setEditing] = useState(false);
  const base = `/api/resources/${r.id}`;

  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-8 px-6 pt-4 pb-24 md:px-12">
      <Link to="/resources" className="self-start text-fg-subtle hover:text-fg">
        ← 資源
      </Link>
      <StatusNote r={r} />
      <div className="grid gap-8 md:grid-cols-[minmax(0,440px)_1fr]">
        <div className="flex flex-col gap-2">
          <Cover src={coverURL(r)} category={r.category} />
          {r.canEdit && <CoverPicker id={r.id} />}
        </div>
        <div className="flex flex-col gap-6">
          <h1 className="text-[28px] leading-tight font-bold break-words">{r.title}</h1>
          <Facts
            rows={[
              ['大小', formatBytes(r.sizeBytes)],
              ['檔案', `${r.fileCount} 個`],
              ['分享者', r.creatorName],
              ['新增', formatWhen(r.publishedAt ?? r.createdAt)],
            ]}
          />
          <div className="flex flex-wrap gap-2">
            <ZipLink href={`${base}/zip`} disabled={r.fileCount === 0} />
            {r.canShare && (
              <Button variant="outline" onClick={() => setSharing(true)}>
                建立分享連結
              </Button>
            )}
            {r.canEdit && (
              <Button variant="ghost" onClick={() => setEditing(true)}>
                編輯
              </Button>
            )}
            {r.canEdit && <DeleteButton r={r} />}
          </div>
        </div>
      </div>

      {r.canEditFiles && <FileUploader resourceId={r.id} />}
      <FileList
        files={r.files}
        href={(f) => `${base}/files/${f.id}`}
        actions={r.canEditFiles ? (f) => <RemoveFile resourceId={r.id} fileId={f.id} /> : undefined}
      />
      {r.status === 'draft' && <SubmitBar r={r} user={user} />}
      <Description text={r.description} />

      {r.canShare && <ShareDialog resourceId={r.id} title={r.title} open={sharing} onClose={() => setSharing(false)} />}
      <Dialog open={editing} onClose={() => setEditing(false)} title="編輯">
        {editing && <EditForm r={r} user={user} onDone={() => setEditing(false)} />}
      </Dialog>
    </main>
  );
}

function StatusNote({ r }: { r: ResourceDetail }) {
  const text = {
    draft: '還沒送出：放好檔案後按「送出」。',
    pending: '等待管理員審核，核准後才會公開。',
    rejected: `沒有通過審核${r.rejectReason ? `：${r.rejectReason}` : '。'}這份上傳 7 天後會刪除。`,
    published: '',
  }[r.status];
  if (!text) return null;
  return <p className="rounded-lg bg-surface px-4 py-3 text-fg-muted">{text}</p>;
}

function SubmitBar({ r, user }: { r: ResourceDetail; user: User }) {
  const queryClient = useQueryClient();
  const submit = $api.useMutation('post', '/resources/{id}/submit', {
    onSuccess: (detail) => {
      queryClient.setQueryData(detailQuery(r.id).queryKey, detail);
      void invalidatePaths(queryClient, '/resources');
    },
  });
  const admin = user.role === 'admin';
  return (
    <div className="flex flex-wrap items-center gap-4 border-t border-line pt-5">
      <span className="flex-1 text-fg-muted">
        {admin ? '送出後會出現在資源區。' : '送出後就不能再改檔案，等管理員核准。'}
      </span>
      {submit.isError && (
        <span role="alert" className="text-accent">
          {errorMessage(submit.error)}
        </span>
      )}
      <Button
        disabled={submit.isPending || r.fileCount === 0}
        onClick={() => submit.mutate({ params: { path: { id: r.id } } })}
      >
        {admin ? '發布' : '送出審核'}
      </Button>
    </div>
  );
}

function EditForm({ r, user, onDone }: { r: ResourceDetail; user: User; onDone: () => void }) {
  const queryClient = useQueryClient();
  const update = $api.useMutation('put', '/resources/{id}');
  return (
    <ResourceForm
      initial={{ title: r.title, category: r.category, description: r.description, note: r.note }}
      withNote={user.role !== 'admin'}
      submitLabel="儲存"
      pendingLabel="儲存中…"
      onCancel={onDone}
      onSubmit={async (fields) => {
        const detail = await update.mutateAsync({ params: { path: { id: r.id } }, body: fields });
        queryClient.setQueryData(detailQuery(r.id).queryKey, detail);
        void invalidatePaths(queryClient, '/resources');
        onDone();
      }}
    />
  );
}

function DeleteButton({ r }: { r: ResourceDetail }) {
  const [confirming, setConfirming] = useState(false);
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const remove = $api.useMutation('delete', '/resources/{id}', {
    onSuccess: async () => {
      queryClient.removeQueries({ queryKey: detailQuery(r.id).queryKey });
      await invalidatePaths(queryClient, '/resources');
      await navigate({ to: r.status === 'published' ? '/resources' : '/resources/mine' });
    },
  });
  return (
    <>
      <Button
        variant="danger"
        disabled={remove.isPending}
        onClick={() => (confirming ? remove.mutate({ params: { path: { id: r.id } } }) : setConfirming(true))}
        onBlur={() => setConfirming(false)}
      >
        {confirming ? '確定刪除？' : '刪除'}
      </Button>
      {remove.isError && (
        <span role="alert" className="self-center text-accent">
          {errorMessage(remove.error)}
        </span>
      )}
    </>
  );
}

function RemoveFile({ resourceId, fileId }: { resourceId: number; fileId: number }) {
  const queryClient = useQueryClient();
  const remove = $api.useMutation('delete', '/resources/{id}/files/{fileId}', {
    onSettled: () => invalidatePaths(queryClient, '/resources'),
  });
  return (
    <Button
      size="sm"
      variant="danger"
      disabled={remove.isPending}
      onClick={() => remove.mutate({ params: { path: { id: resourceId, fileId } } })}
    >
      刪除
    </Button>
  );
}

function CoverPicker({ id }: { id: number }) {
  const input = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const set = useMutation({
    mutationFn: async (file: File) => {
      const res = await fetch(`/api/resources/${id}/cover`, { method: 'PUT', body: file });
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as { detail?: string };
        throw new Error(body.detail ?? `上傳失敗（${res.status}）`);
      }
    },
    onSuccess: () => invalidatePaths(queryClient, '/resources'),
  });
  return (
    <div className="flex items-center gap-3">
      <Button size="sm" variant="ghost" disabled={set.isPending} onClick={() => input.current?.click()}>
        {set.isPending ? '上傳中…' : '換封面'}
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
        <span role="alert" className="text-[13px] text-accent">
          {set.error.message}
        </span>
      )}
    </div>
  );
}
