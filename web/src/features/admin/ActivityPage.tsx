import { useSuspenseQuery } from '@tanstack/react-query';
import { $api, errorMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { chip } from '@/components/ui/pills';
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
      <h1 className="sr-only">{m.admin_tab_activity()}</h1>
      <div className="flex flex-wrap items-center gap-3">
        <div className="flex flex-1 flex-wrap gap-2">
          {activityGroups.map((g) => (
            <button
              key={g.label}
              type="button"
              aria-pressed={g.value === group}
              className={chip(g.value === group)}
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
          className="h-9 rounded-full border border-line bg-raised px-3 text-fg"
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
        <div className="overflow-x-auto rounded-2xl border border-line bg-raised">
          <table className="w-full text-left max-md:block md:min-w-[640px] md:[&_td:first-child]:pl-4 md:[&_th:first-child]:pl-4">
            <thead className="text-[13px] text-fg-subtle max-md:hidden">
              <tr className="border-b border-line">
                <th className="py-2 pr-4 font-normal">{m.activity_col_time()}</th>
                <th className="py-2 pr-4 font-normal">{m.activity_col_who()}</th>
                <th className="py-2 pr-4 font-normal">{m.activity_col_what()}</th>
                <th className="py-2 font-normal">{m.activity_col_where()}</th>
              </tr>
            </thead>
            {/* On phones each entry stacks: when and who, what, then where. */}
            <tbody className="max-md:block">
              {entries.map((e) => (
                <tr
                  key={e.id}
                  className="border-b border-line-soft align-top last:border-b-0 max-md:grid max-md:grid-cols-[auto_1fr] max-md:gap-x-3 max-md:gap-y-0.5 max-md:px-4 max-md:py-2.5 max-md:[&>td]:p-0"
                >
                  <td className="py-2.5 pr-4 whitespace-nowrap text-fg-muted tabular-nums">{formatWhen(e.at)}</td>
                  <td className="py-2.5 pr-4 whitespace-nowrap">{actorLabel(e)}</td>
                  <td className={cn('py-2.5 pr-4 max-md:col-span-2', isWarning(e) && 'text-accent')}>
                    {actionLabel[e.action]}
                    {subjectLabel(e) && <span className="text-fg-muted">　{subjectLabel(e)}</span>}
                  </td>
                  <td className="py-2.5 whitespace-nowrap text-fg-muted max-md:col-span-2 max-md:text-[13px]">
                    {originLabel[e.origin]}
                    <span className="ml-2 font-mono text-[12.5px] text-fg-subtle">{e.ip}</span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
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
