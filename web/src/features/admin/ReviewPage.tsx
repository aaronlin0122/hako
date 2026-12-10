import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { api, errorMessage, unwrap, type ResourceCard, type ReviewItem } from '@/api/client';
import { reviewsQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatBytes, formatWhen } from '@/lib/format';
import { categoryLabel } from '@/features/resources/categories';

/** Friends' uploads waiting for the admin, and the decisions just made. */
export function ReviewPage() {
  const { data } = useSuspenseQuery(reviewsQuery);
  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end gap-4">
          <div className="flex flex-1 flex-col gap-1">
            <h1 className="text-xl font-semibold">待審核</h1>
            <p className="text-fg-subtle">朋友上傳的東西，核准後才會出現在資源區。</p>
          </div>
          <span className="text-fg-muted">
            暫存 {formatBytes(data.stagingBytes)}
            {data.freeBytes > 0 && ` · 硬碟剩 ${formatBytes(data.freeBytes)}`}
          </span>
        </div>
        {data.pending.length === 0 ? (
          <p className="py-8 text-fg-subtle">沒有等待審核的上傳。</p>
        ) : (
          <ul className="flex flex-col gap-4">
            {data.pending.map((r) => (
              <Pending key={r.id} r={r} />
            ))}
          </ul>
        )}
      </section>
      {data.recent.length > 0 && (
        <section className="flex flex-col gap-3">
          <h2 className="font-semibold">最近的決定</h2>
          <ul className="flex flex-col">
            {data.recent.map((r) => (
              <Decided key={r.id} r={r} />
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

function useReviewAction(path: '/admin/reviews/{id}/approve' | '/admin/reviews/{id}/undo', id: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST(path, { params: { path: { id } } })),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['admin', 'reviews'] }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['resources'] }),
  });
}

function Pending({ r }: { r: ReviewItem }) {
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState('');
  const queryClient = useQueryClient();
  const approve = useReviewAction('/admin/reviews/{id}/approve', r.id);
  const reject = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST('/admin/reviews/{id}/reject', { params: { path: { id: r.id } }, body: { reason: reason.trim() } }),
      ),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['admin', 'reviews'] }),
  });
  const error = approve.error ?? reject.error;

  return (
    <li className="flex flex-col gap-3 rounded-lg border border-line p-5">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Link to="/resources/$id" params={{ id: r.id }} className="text-[17px] font-semibold hover:underline">
          {r.title}
        </Link>
        <span className="text-[13px] text-fg-subtle">
          {r.creatorName} · {formatWhen(r.updatedAt)} · {categoryLabel(r.category)} · {r.fileCount} 個檔案 ·{' '}
          {formatBytes(r.sizeBytes)}
        </span>
      </div>
      {r.note && <p className="rounded-md bg-surface px-3 py-2 text-fg-muted">「{r.note}」</p>}
      <details>
        <summary className="cursor-pointer text-fg-muted">預覽檔案</summary>
        <ul className="flex flex-col pt-2">
          {r.files.map((f) => (
            <li key={f.id} className="flex gap-4 py-1 text-[13px]">
              <a
                href={`/api/resources/${r.id}/files/${f.id}`}
                download
                className="min-w-0 flex-1 break-all hover:underline"
              >
                {f.name}
              </a>
              <span className="text-fg-subtle tabular-nums">{formatBytes(f.size)}</span>
            </li>
          ))}
        </ul>
      </details>
      {rejecting ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            reject.mutate();
          }}
        >
          <Field
            label="拒絕的原因"
            hint="會讓上傳的人看到。"
            maxLength={200}
            autoFocus
            value={reason}
            onValueChange={setReason}
          />
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => setRejecting(false)}>
              取消
            </Button>
            <Button type="submit" variant="danger" disabled={reject.isPending}>
              確定拒絕
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex justify-end gap-2">
          <Button variant="danger" onClick={() => setRejecting(true)}>
            拒絕
          </Button>
          <Button disabled={approve.isPending} onClick={() => approve.mutate()}>
            {approve.isPending ? '核准中…' : '核准'}
          </Button>
        </div>
      )}
      {error && (
        <p role="alert" className="text-accent">
          {errorMessage(error)}
        </p>
      )}
    </li>
  );
}

function Decided({ r }: { r: ResourceCard }) {
  const undo = useReviewAction('/admin/reviews/{id}/undo', r.id);
  return (
    <li className="flex items-center gap-4 border-b border-line-soft py-3">
      <span className="min-w-0 flex-1 truncate">
        {r.title}
        <span className="text-fg-subtle"> · {r.creatorName}</span>
      </span>
      <span className={r.status === 'rejected' ? 'text-accent' : 'text-ok'}>
        {r.status === 'rejected' ? `已拒絕${r.rejectReason ? `：${r.rejectReason}` : ''}` : '已核准'}
      </span>
      {r.reviewedAt && <span className="text-fg-subtle">{formatWhen(r.reviewedAt)}</span>}
      <Button size="sm" variant="ghost" disabled={undo.isPending} onClick={() => undo.mutate()}>
        復原
      </Button>
      {undo.isError && (
        <span role="alert" className="text-accent">
          {errorMessage(undo.error)}
        </span>
      )}
    </li>
  );
}
