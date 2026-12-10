import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useEffect } from 'react';
import { invalidatePaths, jobQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { formatBytes } from '@/lib/format';

type ImportProgressProps = { workId: number; jobId: number; title: string; onAgain: () => void };

/** Step 3: the work is in the library; files are placed in the background. */
export function ImportProgress({ workId, jobId, title, onAgain }: ImportProgressProps) {
  const job = useQuery(jobQuery(jobId));
  const queryClient = useQueryClient();
  const status = job.data?.status;

  useEffect(() => {
    if (status === 'done' || status === 'failed') void invalidatePaths(queryClient, '/anime');
  }, [status, queryClient]);

  const done = job.data?.doneUnits ?? 0;
  const total = job.data?.totalUnits ?? 0;
  return (
    <div className="flex max-w-[640px] flex-col gap-6">
      <p className="text-[15px]">
        {status === 'done'
          ? `${title}已加入媒體庫，現在就可以看。`
          : status === 'failed'
            ? `${title}已加入媒體庫，但有些檔案沒有放進去。`
            : `${title}已加入媒體庫，檔案正在背景放進去。`}
      </p>
      <div className="flex flex-col gap-2">
        <div className="flex justify-between text-fg-muted">
          <span>放進媒體庫</span>
          <span className="tabular-nums">
            {status === 'done' ? '完成' : total > 0 ? `${formatBytes(done)} / ${formatBytes(total)}` : '等待中'}
          </span>
        </div>
        <ProgressBar value={status === 'done' ? 1 : total > 0 ? done / total : 0} />
      </div>
      {job.data?.error && (
        <p role="alert" className="text-accent">
          {job.data.error}
        </p>
      )}
      <div className="flex gap-2">
        <Link
          to="/works/$workId"
          params={{ workId }}
          className="rounded-lg bg-primary px-4 py-2.5 font-medium text-on-primary hover:opacity-90"
        >
          打開作品頁
        </Link>
        <Button variant="ghost" onClick={onAgain}>
          再匯入一部
        </Button>
      </div>
    </div>
  );
}
