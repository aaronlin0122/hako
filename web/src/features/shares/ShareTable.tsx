import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { cn } from 'cn';
import { useState } from 'react';
import { $api, errorMessage, type ListedShareLink, type ShareLink } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Facts } from '@/components/ui/facts';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useLinkBase } from '@/features/shell/links';
import { copyText } from '@/lib/clipboard';
import { formatDate, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';

export type ShareKind = ListedShareLink['kind'];

export function kindLabel(kind: ShareKind): string {
  return { anime: m.nav_anime, manga: m.nav_manga, resource: m.nav_resources }[kind]();
}

/** Every path whose answer lists share links, to refresh once one is made or stopped. */
export const sharePaths = ['/resources', '/admin/manga', '/admin/anime', '/admin/shares', '/shares/mine'] as const;

/**
 * Share links still working, each to copy again or stop: all of them for
 * the admin, with who made each; one's own on the account page.
 */
export function ShareTable({ links, showCreator }: { links: ListedShareLink[]; showCreator: boolean }) {
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/shares/{id}', {
    onSettled: () => invalidatePaths(queryClient, ...sharePaths),
  });
  return (
    <Card className="overflow-hidden">
      <Table className="max-md:block md:min-w-[720px] md:[&_td]:px-4 md:[&_th]:px-4">
        <TableHeader className="max-md:hidden">
          <TableRow>
            <TableHead className="py-2.5 font-medium">{m.shares_col_target()}</TableHead>
            {showCreator && <TableHead className="py-2.5 font-medium">{m.shares_col_by()}</TableHead>}
            <TableHead className="py-2.5 font-medium">{m.shares_col_expires()}</TableHead>
            <TableHead className="py-2.5 font-medium">{m.shares_col_use()}</TableHead>
            <TableHead className="py-2.5">
              <span className="sr-only">{m.shares_col_actions()}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        {/* On phones each link stacks: what it opens beside the buttons, then the rest in a line. */}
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
                    {l.public && <Badge>{m.share_link_public()}</Badge>}
                    {m.share_link_created({ date: formatDate(l.createdAt) })}
                  </span>
                </div>
              </TableCell>
              {showCreator && (
                <TableCell
                  className={cn(
                    'py-3.5 text-muted-foreground max-md:col-span-2 max-md:text-[13px]',
                    l.paused && 'text-destructive',
                  )}
                >
                  {l.paused ? m.shares_paused({ name: l.createdBy }) : l.createdBy || m.shares_gone()}
                </TableCell>
              )}
              <TableCell className="py-3.5 text-muted-foreground max-md:col-span-2 max-md:text-[13px]">
                <Facts
                  items={[
                    l.expiresAt ? m.share_link_expires({ date: formatDate(l.expiresAt) }) : m.share_expiry_never(),
                    l.hasPassword && m.share_link_has_password(),
                  ]}
                />
              </TableCell>
              <TableCell className="py-3.5 text-muted-foreground max-md:col-span-2 max-md:text-[13px]">
                <Facts
                  items={[
                    l.kind !== 'resource' && !l.canDownload ? m.share_link_read_only() : shareUse(l),
                    l.tokenLost && m.share_link_old(),
                  ]}
                />
              </TableCell>
              <TableCell className="py-3.5 max-md:col-start-2 max-md:row-start-1">
                <div className="flex justify-end gap-2">
                  {l.token && <CopyLink token={l.token} title={l.title} />}
                  <Button
                    size="sm"
                    variant="destructive"
                    disabled={revoke.isPending && revoke.variables.params.path.id === l.id}
                    aria-label={m.common_action_for({ action: m.common_disable(), name: l.title })}
                    onClick={() => revoke.mutate({ params: { path: { id: l.id } } })}
                  >
                    {m.common_disable()}
                  </Button>
                </div>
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

/** Copies a link made earlier, so it need not be made again to send it on. */
export function CopyLink({ token, title }: { token: string; title?: string }) {
  const { base } = useLinkBase();
  const [copied, setCopied] = useState(false);
  return (
    <Button
      size="sm"
      variant="outline"
      aria-label={title ? m.common_action_for({ action: m.common_copy_link(), name: title }) : undefined}
      onClick={() => {
        void copyText(`${base}/s/${token}`).then(() => {
          setCopied(true);
          setTimeout(() => setCopied(false), 2000);
        });
      }}
    >
      {copied ? m.common_copied() : m.common_copy_link()}
    </Button>
  );
}

/** What the link opens, as a link to it here. */
function Target({ link: l }: { link: ListedShareLink }) {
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

/**
 * How much a link was used: "下載 3 次，最後 昨天 08:58", or that nobody
 * has yet; nothing for a link made before downloads were counted.
 */
export function shareUse({ downloads, lastDownloadAt }: Pick<ShareLink, 'downloads' | 'lastDownloadAt'>): string {
  if (downloads === undefined) return '';
  return lastDownloadAt && downloads > 0
    ? m.share_link_downloads({ count: downloads, when: formatWhen(lastDownloadAt) })
    : m.share_link_unused();
}
