import { Facts } from '@/components/ui/facts';
import { pageFrame } from '@/components/ui/page';
import { cn } from 'cn';
import { Link } from '@tanstack/react-router';
import { BackLink } from '@/components/ui/back-link';
import { useTitle } from '@/components/ui/use-title';
import { Card } from '@/components/ui/card';
import { $api, type ResourceCard, type User } from '@/api/client';
import { canUpload, canUse, startPage } from '@/features/auth/guard';
import { Progress } from '@/components/ui/progress';
import { Badge } from '@/components/ui/badge';
import { buttonVariants } from '@/components/ui/button';
import { formatBytes, formatWhen } from '@/lib/format';
import { kindLabel } from './categories';
import { CoverThumb, coverURL } from './Cover';
import { m } from '@/paraglide/messages';

const statusLabel = {
  draft: m.status_draft(),
  pending: m.status_pending(),
  published: m.status_published(),
  rejected: m.status_rejected(),
} as const;

/** Uploads by what they wait for: the uploader, the admin, nobody. */
const groups: { statuses: ResourceCard['status'][]; label: () => string }[] = [
  { statuses: ['draft', 'rejected'], label: m.mine_group_unfinished },
  { statuses: ['pending'], label: m.mine_group_pending },
  { statuses: ['published'], label: m.mine_group_published },
];

/** The viewer's own uploads with their review status and the quota they use. */
export function MinePage({ user }: { user: User }) {
  useTitle(m.mine_title());
  const { data } = $api.useSuspenseQuery('get', '/resources/mine');
  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-7 pt-6 pb-24 md:pt-8')}>
      {/* A friend who may only upload starts here, or at home: back goes where they may go. */}
      {canUse(user, 'resources') ? (
        <BackLink to="/resources">{m.back_to_resources()}</BackLink>
      ) : (
        startPage(user) === '/' && <BackLink to="/">{m.nav_home()}</BackLink>
      )}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-[28px] font-bold tracking-tight">{m.mine_title()}</h1>
        {canUpload(user) && (
          <Link to="/resources/new" className={buttonVariants()}>
            {user.role === 'admin' ? m.new_resource_admin() : m.new_resource_friend()}
          </Link>
        )}
      </div>
      {(data.quotaBytes > 0 || data.usedBytes > 0) && (
        <Card className="flex flex-col gap-2 p-4 shadow-card">
          <div className="flex justify-between text-muted-foreground">
            <span>{m.mine_quota()}</span>
            <span className="tabular-nums">
              {formatBytes(data.usedBytes)} / {data.quotaBytes > 0 ? formatBytes(data.quotaBytes) : m.quota_unlimited()}
            </span>
          </div>
          {data.quotaBytes > 0 && (
            <>
              <Progress aria-label={m.mine_quota()} value={Math.min(1, data.usedBytes / data.quotaBytes) * 100} />
              <span className="text-[13px] text-subtle-foreground">
                {data.usedBytes < data.quotaBytes
                  ? m.mine_quota_left({ size: formatBytes(data.quotaBytes - data.usedBytes) })
                  : m.upload_quota_full()}
              </span>
            </>
          )}
        </Card>
      )}
      {data.resources.length === 0 ? (
        <p className="py-12 text-center text-subtle-foreground">{m.mine_empty()}</p>
      ) : (
        groups.map((g) => {
          const rows = data.resources.filter((r) => g.statuses.includes(r.status));
          return (
            rows.length > 0 && (
              <section key={g.statuses[0]} className="flex flex-col gap-3">
                <h2 className="font-semibold">
                  {g.label()}
                  <span className="ml-2 font-normal text-subtle-foreground tabular-nums">{rows.length}</span>
                </h2>
                <Card render={<ul />} variant="list">
                  {rows.map((r) => (
                    <Row key={r.id} r={r} />
                  ))}
                </Card>
              </section>
            )
          );
        })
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
      <Link to="/resources/$id" params={{ id: r.id }} className="flex items-start gap-3.5 px-4 py-3.5 hover:bg-accent">
        <CoverThumb
          src={coverURL(r)}
          category={r.category}
          r18={r.r18}
          className="mt-0.5 size-12 rounded-lg max-sm:hidden"
        />
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="flex items-center gap-3">
            <span className="min-w-0 flex-1 truncate font-medium">{r.title}</span>
            <Badge variant={r.status === 'rejected' ? 'destructive' : 'secondary'} className="px-2.5 text-[12.5px]">
              {statusLabel[r.status]}
            </Badge>
          </div>
          <span className="text-[13px] text-subtle-foreground">
            <Facts
              items={[
                kindLabel(r),
                formatBytes(r.sizeBytes),
                m.resource_file_count({ count: r.fileCount }),
                formatWhen(r.updatedAt),
              ]}
            />
          </span>
          {r.status === 'draft' && (
            <span className="text-[13px] text-muted-foreground">
              {m.mine_draft_expires({ hours: hoursLeft(r.updatedAt) })}
            </span>
          )}
          {r.status === 'rejected' && r.rejectReason && (
            <span className="text-[13px] text-destructive">{m.mine_reason({ reason: r.rejectReason })}</span>
          )}
        </div>
      </Link>
    </li>
  );
}
