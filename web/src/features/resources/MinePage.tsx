import { useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { ResourceCard } from '@/api/client';
import { myResourcesQuery } from '@/api/queries';
import { ProgressBar } from '@/components/ui/progress-bar';
import { cn } from '@/lib/cn';
import { formatBytes, formatWhen } from '@/lib/format';
import { categoryLabel } from './categories';

const statusLabel = { draft: '草稿', pending: '待審核', published: '已公開', rejected: '沒有通過' } as const;

/** The viewer's own uploads with their review status and the quota they use. */
export function MinePage() {
  const { data } = useSuspenseQuery(myResourcesQuery);
  return (
    <main className="mx-auto flex max-w-[880px] flex-col gap-7 px-6 pt-4 pb-24">
      <Link to="/resources" className="self-start text-fg-subtle hover:text-fg">
        ← 資源
      </Link>
      <h1 className="text-[28px] font-bold">我的上傳</h1>
      {data.quotaBytes > 0 && (
        <div className="flex flex-col gap-2">
          <div className="flex justify-between text-fg-muted">
            <span>上傳容量</span>
            <span className="tabular-nums">
              {formatBytes(data.usedBytes)} / {formatBytes(data.quotaBytes)}
            </span>
          </div>
          <ProgressBar value={Math.min(1, data.usedBytes / data.quotaBytes)} />
        </div>
      )}
      {data.resources.length === 0 ? (
        <p className="py-12 text-center text-fg-subtle">還沒有上傳過東西。</p>
      ) : (
        <ul className="flex flex-col">
          {data.resources.map((r) => (
            <Row key={r.id} r={r} />
          ))}
        </ul>
      )}
    </main>
  );
}

function Row({ r }: { r: ResourceCard }) {
  return (
    <li className="border-b border-line-soft">
      <Link to="/resources/$id" params={{ id: r.id }} className="flex flex-col gap-1 py-3.5 hover:bg-hover">
        <div className="flex items-center gap-3">
          <span className="min-w-0 flex-1 truncate font-medium">{r.title}</span>
          <span
            className={cn(
              'rounded-full px-2.5 py-0.5 text-[12.5px]',
              r.status === 'rejected' ? 'bg-danger-bg text-accent' : 'bg-surface text-fg-muted',
            )}
          >
            {statusLabel[r.status]}
          </span>
        </div>
        <span className="text-[13px] text-fg-subtle">
          {categoryLabel(r.category)} · {formatBytes(r.sizeBytes)} · {r.fileCount} 個檔案 · {formatWhen(r.updatedAt)}
        </span>
        {r.status === 'rejected' && r.rejectReason && (
          <span className="text-[13px] text-accent">原因：{r.rejectReason}</span>
        )}
      </Link>
    </li>
  );
}
