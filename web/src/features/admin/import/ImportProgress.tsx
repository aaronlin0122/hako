import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, type ReactNode } from 'react';
import { errorMessage, failureMessage, isProblemCode } from '@/api/client';
import { invalidatePaths, jobQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { jobProgress } from '../jobProgress';
import { m } from '@/paraglide/messages';

type ImportProgressProps = {
  jobId: number;
  title: string;
  /** What the import adds to, refreshed when it ends: /anime or /manga. */
  area: string;
  /** The way to what was imported. */
  open: ReactNode;
  onAgain: () => void;
};

/** The last step: the work is in the library; files are placed in the background. */
export function ImportProgress({ jobId, title, area, open, onAgain }: ImportProgressProps) {
  const job = useQuery(jobQuery(jobId));
  const queryClient = useQueryClient();
  const status = job.data?.status;

  // The work is in the library from the start: the admin's list shows it
  // at once, and its episodes and size once the files are placed.
  useEffect(() => {
    void invalidatePaths(queryClient, `/admin${area}`);
  }, [queryClient, area]);
  useEffect(() => {
    // A manga import may also take a friend's upload out of review.
    if (status === 'done' || status === 'failed')
      void invalidatePaths(
        queryClient,
        area,
        `/admin${area}`,
        '/admin/reviews',
        '/admin/attention',
        '/admin/inbox',
        '/resources',
      );
  }, [status, queryClient, area]);

  const done = job.data?.doneUnits ?? 0;
  const total = job.data?.totalUnits ?? 0;
  return (
    <div className="flex max-w-[640px] flex-col gap-6">
      <p className="text-[15px]">
        {status === 'done'
          ? m.import_done({ title })
          : status === 'failed'
            ? m.import_failed({ title })
            : m.import_running({ title })}
      </p>
      <div className="flex flex-col gap-2">
        <div className="flex justify-between text-muted-foreground">
          <span>{m.progress_placing()}</span>
          <span className="tabular-nums">
            {status === 'done'
              ? m.common_done()
              : job.data && total > 0
                ? jobProgress(job.data.kind, done, total)
                : status === 'failed'
                  ? null
                  : m.progress_waiting()}
          </span>
        </div>
        <Progress
          aria-label={m.common_import_progress()}
          value={(status === 'done' ? 1 : total > 0 ? done / total : 0) * 100}
        />
      </div>
      {job.data?.error && (
        <p role="alert" className="text-destructive">
          {failureMessage(job.data.error)}
        </p>
      )}
      {isProblemCode(job.error, 'job_not_found') && (
        <p role="alert" className="text-destructive">
          {errorMessage(job.error)}
        </p>
      )}
      <div className="flex gap-2">
        {open}
        <Button variant="ghost" onClick={onAgain}>
          {m.import_again()}
        </Button>
      </div>
    </div>
  );
}
