import { useSuspenseQuery } from '@tanstack/react-query';
import { $api, errorMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/cn';
import { formatWhen } from '@/lib/format';
import {
  actionLabel,
  activityGroups,
  actorLabel,
  isWarning,
  originLabel,
  subjectLabel,
  type ActivityGroup,
} from './activity';
import { m } from '@/paraglide/messages';

const PAGE = 100;

type ActivityPageProps = {
  group: ActivityGroup | undefined;
  user: number | undefined;
  onFilter: (next: { group?: ActivityGroup | undefined; user?: number | undefined }) => void;
};

const tab =
  '-mb-px border-b-2 pt-2 pb-2.5 text-[14px] data-[on=true]:border-fg data-[on=true]:font-semibold data-[on=true]:text-fg border-transparent text-fg-subtle hover:text-fg cursor-pointer';

/** The access log: who did what, when and from where. */
export function ActivityPage({ group, user, onFilter }: ActivityPageProps) {
  const { data: users } = useSuspenseQuery($api.queryOptions('get', '/admin/users'));
  const log = $api.useInfiniteQuery(
    'get',
    '/admin/activity',
    { params: { query: { group, user } } },
    {
      pageParamName: 'before',
      initialPageParam: 0,
      getNextPageParam: (last) => (last.length === PAGE ? last[last.length - 1]!.id : undefined),
    },
  );
  const entries = log.data?.pages.flat() ?? [];

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-end gap-6 border-b border-line">
        <div className="flex flex-1 flex-wrap gap-5">
          {activityGroups.map((g) => (
            <button
              key={g.label}
              type="button"
              data-on={g.value === group}
              className={tab}
              onClick={() => onFilter({ group: g.value })}
            >
              {g.label}
            </button>
          ))}
        </div>
        <select
          aria-label={m.activity_only_user()}
          value={user ?? 0}
          onChange={(e) => onFilter({ user: Number(e.target.value) || undefined })}
          className="mb-2 h-9 rounded-lg border border-line bg-bg px-2 text-fg"
        >
          <option value={0}>{m.activity_everyone()}</option>
          {users.map((u) => (
            <option key={u.id} value={u.id}>
              {u.displayName}
            </option>
          ))}
        </select>
      </div>

      {log.isPending ? (
        <p className="text-fg-subtle">{m.common_loading()}</p>
      ) : log.isError ? (
        <p role="alert" className="text-accent">
          {errorMessage(log.error)}
        </p>
      ) : entries.length === 0 ? (
        <p className="py-12 text-center text-fg-subtle">{m.activity_empty()}</p>
      ) : (
        <table className="w-full text-left">
          <thead className="text-[13px] text-fg-subtle">
            <tr className="border-b border-line">
              <th className="py-2 pr-4 font-normal">{m.activity_col_time()}</th>
              <th className="py-2 pr-4 font-normal">{m.activity_col_who()}</th>
              <th className="py-2 pr-4 font-normal">{m.activity_col_what()}</th>
              <th className="py-2 font-normal">{m.activity_col_where()}</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((e) => (
              <tr key={e.id} className="border-b border-line-soft align-top">
                <td className="py-2.5 pr-4 whitespace-nowrap text-fg-muted tabular-nums">{formatWhen(e.at)}</td>
                <td className="py-2.5 pr-4 whitespace-nowrap">{actorLabel(e)}</td>
                <td className={cn('py-2.5 pr-4', isWarning(e) && 'text-accent')}>
                  {actionLabel[e.action]}
                  {subjectLabel(e) && <span className="text-fg-muted">　{subjectLabel(e)}</span>}
                </td>
                <td className="py-2.5 whitespace-nowrap text-fg-muted">
                  {originLabel[e.origin]}
                  <span className="ml-2 font-mono text-[12.5px] text-fg-subtle">{e.ip}</span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {log.hasNextPage && (
        <Button
          variant="outline"
          className="self-center"
          disabled={log.isFetchingNextPage}
          onClick={() => void log.fetchNextPage()}
        >
          {log.isFetchingNextPage ? m.common_loading() : m.activity_older()}
        </Button>
      )}
      <p className="text-[13px] text-fg-subtle">{m.activity_kept()}</p>
    </div>
  );
}
