import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { $api, errorMessage, failureMessage, type Attention, type Job } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { cn } from '@/lib/cn';
import { formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';

// While something is queued or running, look again every two seconds.
const jobsQuery = $api.queryOptions('get', '/admin/jobs', undefined, {
  refetchInterval: (q) =>
    q.state.data?.jobs.some((j) => j.status === 'queued' || j.status === 'running') ? 2000 : false,
});

/** What needs the admin, then the background jobs. */
export function TasksPage() {
  const { data: attention } = useSuspenseQuery($api.queryOptions('get', '/admin/attention'));
  const { data } = useSuspenseQuery(jobsQuery);
  return (
    <div className="flex max-w-[880px] flex-col gap-10">
      <section className="flex flex-col gap-3">
        <h2 className="text-xl font-semibold">{m.tasks_attention()}</h2>
        {attention.items.length === 0 ? (
          <p className="text-fg-subtle">{m.tasks_attention_none()}</p>
        ) : (
          <ul className="flex flex-col">
            {attention.items.map((a) => (
              <AttentionRow key={a.kind} item={a} />
            ))}
          </ul>
        )}
      </section>
      <section className="flex flex-col gap-3">
        <h2 className="text-xl font-semibold">{m.tasks_jobs()}</h2>
        {data.jobs.length === 0 ? (
          <p className="text-fg-subtle">{m.tasks_jobs_none()}</p>
        ) : (
          <ul className="flex flex-col">
            {data.jobs.map((j) => (
              <JobRow key={j.id} job={j} />
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function attentionText(a: Attention): ReactNode {
  switch (a.kind) {
    case 'jobs_failed':
      return m.tasks_attention_jobs_failed({ count: a.count ?? 0 });
    case 'backup_off':
      return m.tasks_attention_backup_off();
    case 'backup_failed':
      return m.tasks_attention_backup_failed({ reason: a.error ? failureMessage(a.error) : '' });
    case 'backup_overdue':
      return m.tasks_attention_backup_overdue({ when: a.date ? formatWhen(a.date) : '' });
    case 'backup_low_space':
      return m.tasks_attention_backup_low_space();
    case 'update_available':
      return m.tasks_attention_update_available({ version: a.version ?? '' });
    case 'update_token_needed':
      return m.tasks_attention_update_token_needed();
    case 'update_token_expiring':
      return m.tasks_attention_update_token_expiring({ when: a.date ? formatWhen(a.date) : '' });
    case 'ffmpeg_failed':
      return m.tasks_attention_ffmpeg_failed({ reason: a.error ? failureMessage(a.error) : '' });
  }
}

function AttentionRow({ item }: { item: Attention }) {
  // Everything but failed jobs is dealt with in the settings.
  const action =
    item.kind === 'jobs_failed' ? null : (
      <Link to="/admin/settings" className="shrink-0 text-[13px] text-fg underline underline-offset-4">
        {m.tasks_attention_open_settings()}
      </Link>
    );
  return (
    <li className="flex items-center gap-4 border-b border-line-soft py-3">
      <span className="size-1.5 shrink-0 rounded-full bg-accent" aria-hidden />
      <span className="flex-1 text-fg">{attentionText(item)}</span>
      {action}
    </li>
  );
}

const kindLabel: Record<Job['kind'], () => string> = {
  'anime.import': m.tasks_kind_anime_import,
  'media.analyze': m.tasks_kind_media_analyze,
  'resource.import': m.tasks_kind_resource_import,
};

const statusLabel: Record<Job['status'], () => string> = {
  queued: m.tasks_status_queued,
  running: m.tasks_status_running,
  done: m.tasks_status_done,
  failed: m.tasks_status_failed,
};

function JobRow({ job: j }: { job: Job }) {
  const queryClient = useQueryClient();
  const params = { params: { path: { id: j.id } } };
  const refresh = { onSuccess: () => invalidatePaths(queryClient, '/admin/jobs', '/admin/attention') };
  const retry = $api.useMutation('post', '/admin/jobs/{id}/retry', refresh);
  const dismiss = $api.useMutation('delete', '/admin/jobs/{id}', refresh);
  const failed = retry.error ?? dismiss.error;
  const when = j.finishedAt ?? j.startedAt ?? j.createdAt;

  return (
    <li className="flex flex-col gap-1.5 border-b border-line-soft py-3">
      <div className="flex items-center gap-4">
        <span className="min-w-0 flex-1 truncate">
          <span className="font-medium">{kindLabel[j.kind]()}</span>
          {j.subject && <span className="text-fg-muted">　{j.subject}</span>}
        </span>
        <span className={cn('text-[13px]', j.status === 'failed' ? 'text-accent' : 'text-fg-subtle')}>
          {statusLabel[j.status]()}
        </span>
        <span className="w-28 text-right text-[13px] text-fg-subtle">{formatWhen(when)}</span>
      </div>
      {j.status === 'running' && j.totalUnits > 0 && (
        <div className="flex items-center gap-3">
          <ProgressBar value={j.doneUnits / j.totalUnits} className="max-w-[320px] flex-1" />
          <span className="text-[13px] text-fg-subtle tabular-nums">
            {j.doneUnits} / {j.totalUnits}
          </span>
        </div>
      )}
      {j.status === 'failed' && (
        <div className="flex flex-wrap items-center gap-2">
          {j.error && <span className="flex-1 text-[13px] text-accent">{failureMessage(j.error)}</span>}
          <Button size="sm" variant="outline" disabled={retry.isPending} onClick={() => retry.mutate(params)}>
            {m.tasks_retry()}
          </Button>
          <Button size="sm" variant="ghost" disabled={dismiss.isPending} onClick={() => dismiss.mutate(params)}>
            {m.tasks_dismiss()}
          </Button>
        </div>
      )}
      {failed && <p className="text-[13px] text-accent">{errorMessage(failed)}</p>}
    </li>
  );
}
