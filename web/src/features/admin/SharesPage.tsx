import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { cn } from 'cn';
import { useDeferredValue, useState } from 'react';
import { $api, errorMessage, type AdminShareLink } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Facts } from '@/components/ui/facts';
import { Input } from '@/components/ui/input';
import { Pills } from '@/components/ui/pills';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { shareUse } from '@/features/shares/ShareDialog';
import { formatDate } from '@/lib/format';
import { m } from '@/paraglide/messages';

type Kind = AdminShareLink['kind'];

function kindLabel(kind: Kind): string {
  return { anime: m.nav_anime, manga: m.nav_manga, resource: m.nav_resources }[kind]();
}

/** Every share link still working, whoever made it, to find and stop. */
export function SharesPage() {
  const { data: links } = useSuspenseQuery($api.queryOptions('get', '/admin/shares'));
  const [kind, setKind] = useState<Kind>();
  const [q, setQ] = useState('');
  const query = useDeferredValue(q).trim().toLowerCase();
  const shown = links.filter(
    (l) =>
      (!kind || l.kind === kind) &&
      (!query || l.title.toLowerCase().includes(query) || l.createdBy.toLowerCase().includes(query)),
  );
  const count = (k: Kind) => links.filter((l) => l.kind === k).length;

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold">{m.admin_tab_shares()}</h1>
        <p className="text-subtle-foreground">{m.shares_intro()}</p>
      </div>
      {links.length === 0 ? (
        <p className="py-12 text-center text-subtle-foreground">{m.shares_none()}</p>
      ) : (
        <>
          <div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center">
            <Pills
              label={m.shares_kind()}
              options={[
                { value: undefined, label: m.common_all(), count: links.length },
                ...(['anime', 'manga', 'resource'] as const).map((k) => ({
                  value: k,
                  label: kindLabel(k),
                  count: count(k),
                })),
              ]}
              value={kind}
              onChange={setKind}
              className="min-w-0 flex-1 flex-wrap"
            />
            <Input
              type="search"
              aria-label={m.shares_search()}
              placeholder={m.shares_search()}
              value={q}
              onChange={(e) => setQ(e.target.value)}
              className="h-10 rounded-full px-4 sm:w-64"
            />
          </div>
          {shown.length === 0 ? (
            <p className="py-12 text-center text-subtle-foreground">{m.shares_not_found()}</p>
          ) : (
            <ShareTable links={shown} />
          )}
        </>
      )}
    </div>
  );
}

function ShareTable({ links }: { links: AdminShareLink[] }) {
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/shares/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/admin/shares', '/resources', '/admin/manga', '/admin/anime'),
  });
  return (
    <Card className="overflow-hidden">
      <Table className="max-md:block md:min-w-[720px] md:[&_td]:px-4 md:[&_th]:px-4">
        <TableHeader className="max-md:hidden">
          <TableRow>
            <TableHead className="py-2.5 font-medium">{m.shares_col_target()}</TableHead>
            <TableHead className="py-2.5 font-medium">{m.shares_col_by()}</TableHead>
            <TableHead className="py-2.5 font-medium">{m.shares_col_expires()}</TableHead>
            <TableHead className="py-2.5 font-medium">{m.shares_col_use()}</TableHead>
            <TableHead className="py-2.5">
              <span className="sr-only">{m.shares_col_actions()}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        {/* On phones each link stacks: what it opens beside the button, then the rest in a line. */}
        <TableBody className="max-md:block">
          {links.map((l) => (
            <TableRow
              key={l.id}
              className="max-md:grid max-md:grid-cols-[minmax(0,1fr)_auto] max-md:items-center max-md:gap-x-3 max-md:gap-y-1 max-md:px-4 max-md:py-3 max-md:[&>td]:p-0"
            >
              <TableCell className="py-3.5 max-md:col-start-1 max-md:row-start-1">
                <div className="flex min-w-0 flex-col gap-1">
                  <Target link={l} />
                  <span className="flex flex-wrap items-center gap-1.5 text-[13px] text-subtle-foreground">
                    <Badge variant="secondary">{kindLabel(l.kind)}</Badge>
                    {m.share_link_created({ date: formatDate(l.createdAt) })}
                  </span>
                </div>
              </TableCell>
              <TableCell
                className={cn(
                  'py-3.5 text-muted-foreground max-md:col-span-2 max-md:text-[13px]',
                  l.paused && 'text-destructive',
                )}
              >
                {l.paused ? m.shares_paused({ name: l.createdBy }) : l.createdBy || m.shares_gone()}
              </TableCell>
              <TableCell className="py-3.5 text-muted-foreground max-md:col-span-2 max-md:text-[13px]">
                <Facts
                  items={[
                    l.expiresAt ? m.share_link_expires({ date: formatDate(l.expiresAt) }) : m.share_expiry_never(),
                    l.hasPassword && m.share_link_has_password(),
                  ]}
                />
              </TableCell>
              <TableCell className="py-3.5 text-muted-foreground max-md:col-span-2 max-md:text-[13px]">
                {l.kind !== 'resource' && !l.canDownload ? m.share_link_read_only() : shareUse(l)}
              </TableCell>
              <TableCell className="py-3.5 text-right max-md:col-start-2 max-md:row-start-1">
                <Button
                  size="sm"
                  variant="destructive"
                  disabled={revoke.isPending && revoke.variables.params.path.id === l.id}
                  aria-label={m.common_action_for({ action: m.common_disable(), name: l.title })}
                  onClick={() => revoke.mutate({ params: { path: { id: l.id } } })}
                >
                  {m.common_disable()}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {revoke.isError && (
        <p role="alert" className="p-4 text-destructive">
          {errorMessage(revoke.error)}
        </p>
      )}
    </Card>
  );
}

/** What the link opens, as a link to it here. */
function Target({ link: l }: { link: AdminShareLink }) {
  const title = l.title || m.shares_no_title();
  const className = 'w-fit max-w-full font-medium wrap-break-word hover:underline hover:underline-offset-4';
  if (l.kind === 'anime')
    return (
      <Link to="/works/$workId" params={{ workId: l.targetId }} className={className}>
        {title}
      </Link>
    );
  if (l.kind === 'manga')
    return (
      <Link to="/manga/$mangaId" params={{ mangaId: l.targetId }} className={className}>
        {title}
      </Link>
    );
  return (
    <Link to="/resources/$id" params={{ id: l.targetId }} className={className}>
      {title}
    </Link>
  );
}
