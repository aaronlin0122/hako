import { Fragment } from 'react';
import { useSuspenseQuery } from '@tanstack/react-query';
import { $api, errorMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Pills } from '@/components/ui/pills';
import { cn } from 'cn';
import { formatDay, formatTime } from '@/lib/format';
import {
  actionLabel,
  activityGroups,
  actorLabel,
  collapse,
  isWarning,
  originLabel,
  subjectLabel,
  type ActivityGroup,
} from './activity';
import { m } from '@/paraglide/messages';
import { pageTitle } from '@/components/ui/headings';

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
  const runs = collapse(entries);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center justify-between gap-3">
        <h1 className={pageTitle}>{m.admin_tab_activity()}</h1>
        <Select
          items={[
            { value: 0, label: m.activity_everyone() },
            ...users.map((u) => ({ value: u.id, label: u.displayName })),
          ]}
          value={user ?? 0}
          onValueChange={(v) => onFilter({ user: v || undefined })}
        >
          <SelectTrigger aria-label={m.activity_only_user()}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={0}>{m.activity_everyone()}</SelectItem>
            {users.map((u) => (
              <SelectItem key={u.id} value={u.id}>
                {u.displayName}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <Pills
        label={m.admin_tab_activity()}
        options={activityGroups}
        value={group}
        onChange={(g) => onFilter({ group: g })}
      />

      {log.isPending ? (
        <p className="text-subtle-foreground">{m.common_loading()}</p>
      ) : log.isError ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-destructive">
            {errorMessage(log.error)}
          </p>
          <Button variant="outline" size="sm" disabled={log.isFetching} onClick={() => void log.refetch()}>
            {m.common_retry()}
          </Button>
        </div>
      ) : entries.length === 0 ? (
        <p className="py-12 text-center text-subtle-foreground">{m.activity_empty()}</p>
      ) : (
        <Card className="overflow-hidden">
          <Table className="max-md:block md:min-w-[640px] md:[&_td:first-child]:pl-4 md:[&_th:first-child]:pl-4 md:[&_td:last-child]:pr-4 md:[&_th:last-child]:pr-4">
            <TableHeader className="max-md:hidden">
              <TableRow>
                <TableHead className="py-2 pr-4 font-normal">{m.activity_col_time()}</TableHead>
                <TableHead className="py-2 pr-4 font-normal">{m.activity_col_who()}</TableHead>
                <TableHead className="py-2 pr-4 font-normal">{m.activity_col_what()}</TableHead>
                <TableHead className="py-2 font-normal">{m.activity_col_where()}</TableHead>
              </TableRow>
            </TableHeader>
            {/* On phones each entry stacks: when and who, what, then where. */}
            <TableBody className="max-md:block">
              {runs.map(({ entry: e, count, since }, i) => (
                <Fragment key={e.id}>
                  {(i === 0 || formatDay(runs[i - 1]!.entry.at) !== formatDay(e.at)) && (
                    <TableRow className="bg-muted/60 hover:bg-muted/60 max-md:block">
                      <TableCell
                        colSpan={4}
                        className="py-1.5 text-[13px] font-medium text-muted-foreground max-md:block max-md:px-4"
                      >
                        {formatDay(e.at)}
                      </TableCell>
                    </TableRow>
                  )}
                  <TableRow className="align-top max-md:grid max-md:grid-cols-[auto_minmax(0,1fr)] max-md:gap-x-3 max-md:gap-y-0.5 max-md:px-4 max-md:py-2.5 max-md:[&>td]:p-0">
                    <TableCell className="py-2.5 pr-4 whitespace-nowrap text-muted-foreground tabular-nums">
                      {formatTime(e.at)}
                    </TableCell>
                    <TableCell className="py-2.5 pr-4 wrap-anywhere">{actorLabel(e)}</TableCell>
                    <TableCell
                      className={cn('py-2.5 pr-4 wrap-anywhere max-md:col-span-2', isWarning(e) && 'text-destructive')}
                    >
                      {actionLabel[e.action]}
                      {subjectLabel(e) && <span className="text-muted-foreground">　{subjectLabel(e)}</span>}
                      {count > 1 && (
                        <span className="ml-2 text-[13px] text-subtle-foreground">
                          {m.activity_repeated({ count, time: formatTime(since) })}
                        </span>
                      )}
                    </TableCell>
                    <TableCell className="py-2.5 text-muted-foreground max-md:col-span-2 max-md:text-[13px] md:whitespace-nowrap">
                      {originLabel[e.origin]}
                      <span className="ml-2 font-mono text-[12.5px] wrap-anywhere text-subtle-foreground">{e.ip}</span>
                    </TableCell>
                  </TableRow>
                </Fragment>
              ))}
            </TableBody>
          </Table>
        </Card>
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
      <p className="text-[13px] text-subtle-foreground">{m.activity_kept()}</p>
    </div>
  );
}
