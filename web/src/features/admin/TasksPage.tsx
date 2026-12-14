import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useEffect, useRef } from 'react';
import { Card } from '@/components/ui/card';
import { $api, errorMessage, failureMessage, type Job } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { Badge } from '@/components/ui/badge';
import { cn } from 'cn';
import { formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { pageTitle } from '@/components/ui/headings';
import { jobProgress } from './jobProgress';

// While something is queued or running, look again every two seconds.
const jobsQuery = $api.queryOptions('get', '/admin/jobs', undefined, {
  refetchInterval: (q) =>
    q.state.data?.jobs.some((j) => j.status === 'queued' || j.status === 'running') ? 2000 : false,
});

/**
 * Jobs as polled, and what needs the admin asked again when one ends: a
 * failed one is listed there, and the menu's counts change with it.
 */
export function useJobs() {
  const { data } = useSuspenseQuery(jobsQuery);
  const queryClient = useQueryClient();
  const active = data.jobs.filter((j) => j.status === 'queued' || j.status === 'running').length;
  const before = useRef(active);
  useEffect(() => {
    if (active < before.current) void invalidatePaths(queryClient, '/admin/attention');
    before.current = active;
  }, [active, queryClient]);
  return data;
}

/** The background jobs: what runs now, what failed, what finished lately. */
export function TasksPage() {
  const data = useJobs();
  return (
    <section className="flex flex-col gap-3">
      <h1 className={pageTitle}>{m.admin_tab_tasks()}</h1>
      {data.jobs.length === 0 ? (
        <p className="text-subtle-foreground">{m.tasks_jobs_none()}</p>
      ) : (
        <Card render={<ul />} variant="list">
          {data.jobs.map((j) => (
            <JobRow key={j.id} job={j} />
          ))}
        </Card>
      )}
    </section>
  );
}

const kindLabel: Record<Job['kind'], () => string> = {
  'anime.import': m.tasks_kind_anime_import,
  'manga.import': m.tasks_kind_manga_import,
  'manga.view': m.tasks_kind_manga_view,
  'media.analyze': m.tasks_kind_media_analyze,
  'resource.import': m.tasks_kind_resource_import,
};

const statusLabel: Record<Job['status'], () => string> = {
  queued: m.tasks_status_queued,
  running: m.tasks_status_running,
  done: m.tasks_status_done,
  failed: m.tasks_status_failed,
};

export function JobRow({ job: j }: { job: Job }) {
  const queryClient = useQueryClient();
  const params = { params: { path: { id: j.id } } };
  const refresh = { onSuccess: () => invalidatePaths(queryClient, '/admin/jobs', '/admin/attention') };
  const retry = $api.useMutation('post', '/admin/jobs/{id}/retry', refresh);
  const dismiss = $api.useMutation('delete', '/admin/jobs/{id}', refresh);
  const failed = retry.error ?? dismiss.error;
  const when = j.finishedAt ?? j.startedAt ?? j.createdAt;

  return (
    <li className="flex flex-col gap-1.5 px-4 py-3">
      {/* A phone gives the name its own line, with when and how it went under it. */}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <span className="min-w-0 max-sm:basis-full sm:flex-1 sm:truncate">
          <span className="font-medium">{kindLabel[j.kind]()}</span>
          {j.subject && <span className="text-muted-foreground">　{j.subject}</span>}
        </span>
        <Badge
          variant={j.status === 'failed' ? 'destructive' : j.status === 'done' ? 'ghost' : 'secondary'}
          className={cn(
            'px-2.5 text-[12px] max-sm:order-1',
            j.status !== 'failed' && j.status !== 'done' && 'text-foreground',
            j.status === 'done' && 'max-sm:px-0',
          )}
        >
          {statusLabel[j.status]()}
        </Badge>
        <span className="shrink-0 text-right text-[13px] text-subtle-foreground sm:w-28">{formatWhen(when)}</span>
      </div>
      {j.status === 'running' && j.totalUnits > 0 && (
        <div className="flex items-center gap-3">
          <Progress
            aria-label={m.tasks_progress()}
            value={(j.doneUnits / j.totalUnits) * 100}
            className="max-w-[320px] flex-1"
          />
          <span className="text-[13px] text-subtle-foreground tabular-nums">
            {jobProgress(j.kind, j.doneUnits, j.totalUnits)}
          </span>
        </div>
      )}
      {j.status === 'failed' && (
        <div className="flex flex-wrap items-center gap-2">
          {j.error && <span className="flex-1 text-[13px] text-destructive">{failureMessage(j.error)}</span>}
          <Button size="sm" variant="outline" disabled={retry.isPending} onClick={() => retry.mutate(params)}>
            {m.tasks_retry()}
          </Button>
          <Button size="sm" variant="ghost" disabled={dismiss.isPending} onClick={() => dismiss.mutate(params)}>
            {m.tasks_dismiss()}
          </Button>
        </div>
      )}
      {failed && <p className="text-[13px] text-destructive">{errorMessage(failed)}</p>}
    </li>
  );
}
