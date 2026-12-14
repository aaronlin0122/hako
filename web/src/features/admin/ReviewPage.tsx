import { Facts } from '@/components/ui/facts';
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Card } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, errorMessage, type ResourceCard, type ResourceFile, type ReviewItem } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button, buttonVariants } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { formatBytes, formatWhen } from '@/lib/format';
import { kindLabel } from '@/features/resources/categories';
import { m } from '@/paraglide/messages';
import { FilePath } from '@/components/ui/file-path';
import { FileName, useFilePreview } from '@/features/resources/FilePreview';
import { coverURL } from '@/features/resources/Cover';
import { pageTitle, sectionTitle } from '@/components/ui/headings';

/** Friends' uploads waiting for the admin, and the decisions just made. */
export function ReviewPage() {
  const { data } = useSuspenseQuery($api.queryOptions('get', '/admin/reviews'));
  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end gap-4">
          {/* Too narrow for both, the space figures go under the lead. */}
          <div className="flex min-w-64 flex-1 flex-col gap-1">
            <h1 className={pageTitle}>{m.admin_tab_review()}</h1>
            <p className="text-subtle-foreground">{m.review_intro()}</p>
          </div>
          <span className="text-muted-foreground">
            {m.review_staging({ size: formatBytes(data.stagingBytes) })}
            {data.freeBytes > 0 && m.review_free({ size: formatBytes(data.freeBytes) })}
          </span>
        </div>
        {data.pending.length === 0 ? (
          <p className="py-8 text-subtle-foreground">{m.review_empty()}</p>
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
          <h2 className={sectionTitle}>{m.review_recent()}</h2>
          <Card render={<ul />} variant="list">
            {data.recent.map((r) => (
              <Decided key={r.id} r={r} />
            ))}
          </Card>
        </section>
      )}
    </div>
  );
}

/** After a decision: the review page changes, and so may the resource area. */
function useAfterDecision() {
  const queryClient = useQueryClient();
  return { onSettled: () => invalidatePaths(queryClient, '/admin/reviews', '/admin/attention', '/resources') };
}

function Pending({ r }: { r: ReviewItem }) {
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState('');
  const after = useAfterDecision();
  const approve = $api.useMutation('post', '/admin/reviews/{id}/approve', after);
  const reject = $api.useMutation('post', '/admin/reviews/{id}/reject', after);
  const error = approve.error ?? reject.error;
  const fileURL = (f: ResourceFile) => `/api/resources/${r.id}/files/${f.id}`;
  const preview = useFilePreview(r.files, fileURL, {
    keepPlace: false,
    album: { title: r.title, cover: coverURL(r, 'full') },
  });

  return (
    <li className="flex flex-col gap-3 rounded-lg border border-border p-5">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Link to="/resources/$id" params={{ id: r.id }} className="text-[17px] font-semibold hover:underline">
          {r.title}
        </Link>
        <span className="text-[13px] text-subtle-foreground">
          <Facts
            items={[
              r.creatorName,
              formatWhen(r.updatedAt),
              kindLabel(r),
              m.resource_file_count({ count: r.fileCount }),
              formatBytes(r.sizeBytes),
            ]}
          />
        </span>
      </div>
      {r.note && (
        <p className="rounded-md bg-muted px-3 py-2 text-muted-foreground">{m.review_note({ note: r.note })}</p>
      )}
      <Collapsible>
        <CollapsibleTrigger className="text-muted-foreground">{m.review_preview()}</CollapsibleTrigger>
        <CollapsibleContent>
          <ul className="flex flex-col pt-2">
            {r.files.map((f) => (
              <li key={f.id} className="flex gap-4 py-1 text-[13px]">
                {f.preview === 'none' ? (
                  <a href={fileURL(f)} download className="min-w-0 flex-1 break-all hover:underline">
                    <FilePath name={f.name} />
                  </a>
                ) : (
                  <FileName file={f} onOpen={preview.open} className="min-w-0 flex-1 break-all" />
                )}
                <span className="text-subtle-foreground tabular-nums">{formatBytes(f.size)}</span>
              </li>
            ))}
          </ul>
        </CollapsibleContent>
      </Collapsible>
      {/* Outside the collapsible: closing it would take the music playing with it. */}
      {preview.viewers}
      {rejecting ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            reject.mutate({ params: { path: { id: r.id } }, body: { reason: reason.trim() } });
          }}
        >
          <TextField
            label={m.review_reason()}
            hint={m.review_reason_hint()}
            maxLength={200}
            autoFocus
            value={reason}
            onValueChange={setReason}
          />
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => setRejecting(false)}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" variant="destructive" disabled={reject.isPending}>
              {m.review_confirm_reject()}
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex justify-end gap-2">
          <Button variant="destructive" onClick={() => setRejecting(true)}>
            {m.review_reject()}
          </Button>
          {r.mangaSource ? (
            // A manga upload is not published: the admin imports it, choosing the book and the volumes.
            <Link
              to="/admin/manga/import"
              search={{ source: r.mangaSource, title: r.title, r18: r.r18 || undefined }}
              className={buttonVariants()}
            >
              {m.review_import_manga()}
            </Link>
          ) : (
            <Button disabled={approve.isPending} onClick={() => approve.mutate({ params: { path: { id: r.id } } })}>
              {approve.isPending ? m.review_approving() : m.review_approve()}
            </Button>
          )}
        </div>
      )}
      {error && (
        <p role="alert" className="text-destructive">
          {errorMessage(error)}
        </p>
      )}
    </li>
  );
}

function Decided({ r }: { r: ResourceCard }) {
  const undo = $api.useMutation('post', '/admin/reviews/{id}/undo', useAfterDecision());
  return (
    <li className="flex items-center gap-4 px-4 py-3">
      <span className="min-w-0 flex-1 truncate">
        {r.title}
        <span className="text-subtle-foreground">
          {m.common_title_separator()}
          {r.creatorName}
        </span>
      </span>
      <span className={r.status === 'rejected' ? 'text-destructive' : 'text-success'}>
        {r.status === 'rejected'
          ? r.rejectReason
            ? m.review_rejected_reason({ reason: r.rejectReason })
            : m.review_rejected()
          : m.review_approved()}
      </span>
      {r.reviewedAt && <span className="text-subtle-foreground">{formatWhen(r.reviewedAt)}</span>}
      <Button
        size="sm"
        variant="ghost"
        disabled={undo.isPending}
        onClick={() => undo.mutate({ params: { path: { id: r.id } } })}
      >
        {m.review_undo()}
      </Button>
      {undo.isError && (
        <span role="alert" className="text-destructive">
          {errorMessage(undo.error)}
        </span>
      )}
    </li>
  );
}
