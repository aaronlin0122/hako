import { Link } from '@tanstack/react-router';
import { useTitle } from '@/components/ui/use-title';
import { cardList } from '@/components/ui/card';
import { $api, type ResourceCard } from '@/api/client';
import { Progress } from '@/components/ui/progress';
import { cn } from '@/lib/cn';
import { formatBytes, formatWhen } from '@/lib/format';
import { categoryLabel } from './categories';
import { m } from '@/paraglide/messages';

const statusLabel = {
  draft: m.status_draft(),
  pending: m.status_pending(),
  published: m.status_published(),
  rejected: m.status_rejected(),
} as const;

/** The viewer's own uploads with their review status and the quota they use. */
export function MinePage() {
  useTitle(m.mine_title());
  const { data } = $api.useSuspenseQuery('get', '/resources/mine');
  return (
    <main className="mx-auto flex max-w-[880px] flex-col gap-7 px-5 pt-6 pb-24 md:pt-8">
      <Link to="/resources" className="self-start text-[14px] text-subtle-foreground hover:text-foreground">
        {m.back_to_resources()}
      </Link>
      <h1 className="text-[28px] font-bold tracking-tight">{m.mine_title()}</h1>
      {data.quotaBytes > 0 && (
        <div className="flex flex-col gap-2 rounded-2xl border border-border bg-card p-4 shadow-card">
          <div className="flex justify-between text-muted-foreground">
            <span>{m.mine_quota()}</span>
            <span className="tabular-nums">
              {formatBytes(data.usedBytes)} / {formatBytes(data.quotaBytes)}
            </span>
          </div>
          <Progress aria-label={m.mine_quota()} value={Math.min(1, data.usedBytes / data.quotaBytes) * 100} />
        </div>
      )}
      {data.resources.length === 0 ? (
        <p className="py-12 text-center text-subtle-foreground">{m.mine_empty()}</p>
      ) : (
        <ul className={cardList}>
          {data.resources.map((r) => (
            <Row key={r.id} r={r} />
          ))}
        </ul>
      )}
    </main>
  );
}

// The server removes a draft nobody added to for two days (resources.draftTTL).
const draftHours = 48;

/** Whole hours until an untouched draft is removed, at least 1. */
function hoursLeft(updatedAt: string): number {
  return Math.max(1, Math.ceil(draftHours - (Date.now() - new Date(updatedAt).getTime()) / 3_600_000));
}

function Row({ r }: { r: ResourceCard }) {
  return (
    <li>
      <Link to="/resources/$id" params={{ id: r.id }} className="flex flex-col gap-1 px-4 py-3.5 hover:bg-accent">
        <div className="flex items-center gap-3">
          <span className="min-w-0 flex-1 truncate font-medium">{r.title}</span>
          <span
            className={cn(
              'rounded-full px-2.5 py-0.5 text-[12.5px]',
              r.status === 'rejected' ? 'bg-destructive-muted text-primary' : 'bg-muted text-muted-foreground',
            )}
          >
            {statusLabel[r.status]}
          </span>
        </div>
        <span className="text-[13px] text-subtle-foreground">
          {categoryLabel(r.category)} · {formatBytes(r.sizeBytes)} · {m.resource_file_count({ count: r.fileCount })} ·{' '}
          {formatWhen(r.updatedAt)}
        </span>
        {r.status === 'draft' && (
          <span className="text-[13px] text-muted-foreground">
            {m.mine_draft_expires({ hours: hoursLeft(r.updatedAt) })}
          </span>
        )}
        {r.status === 'rejected' && r.rejectReason && (
          <span className="text-[13px] text-primary">{m.mine_reason({ reason: r.rejectReason })}</span>
        )}
      </Link>
    </li>
  );
}
