import { Facts } from '@/components/ui/facts';
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { buttonVariants } from '@/components/ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Card } from '@/components/ui/card';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { formatBytes, formatWhen } from '@/lib/format';
import { categoryLabel } from '@/features/resources/categories';
import type { components } from '@/api/schema.gen';
import { m } from '@/paraglide/messages';
import { pageTitle } from '@/components/ui/headings';

type Entry = components['schemas']['InboxEntry'];

/** Checked again this often while the page is open, so new drops show up. */
const inboxRefresh = 30_000;

/** What was put into the anime and files folders by hand, waiting to be sorted. */
export function InboxPage() {
  const { data } = useSuspenseQuery({
    ...$api.queryOptions('get', '/admin/inbox'),
    refetchInterval: inboxRefresh,
  });
  const [showSkipped, setShowSkipped] = useState(false);
  const waiting = data.entries.filter((e) => !e.skipped);
  const skipped = data.entries.filter((e) => e.skipped);

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-1">
        <h1 className={pageTitle}>{m.admin_tab_inbox()}</h1>
        <p className="text-subtle-foreground">
          {m.inbox_intro()}
          <InfoTip>{m.inbox_more()}</InfoTip>
        </p>
      </div>
      {waiting.length === 0 ? (
        <p className="py-8 text-subtle-foreground">{m.inbox_empty()}</p>
      ) : (
        <Card render={<ul />} variant="list">
          {waiting.map((e) => (
            <Row key={e.path} e={e} />
          ))}
        </Card>
      )}
      {skipped.length > 0 && (
        <Collapsible open={showSkipped} onOpenChange={setShowSkipped} className="flex flex-col gap-2">
          <CollapsibleTrigger className="self-start text-muted-foreground">
            {showSkipped
              ? m.inbox_hide_skipped({ count: skipped.length })
              : m.inbox_show_skipped({ count: skipped.length })}
          </CollapsibleTrigger>
          <CollapsibleContent>
            <Card render={<ul />} variant="list">
              {skipped.map((e) => (
                <Row key={e.path} e={e} />
              ))}
            </Card>
          </CollapsibleContent>
        </Collapsible>
      )}
    </div>
  );
}

function Row({ e }: { e: Entry }) {
  const queryClient = useQueryClient();
  const skip = $api.useMutation('put', '/admin/inbox/skipped', {
    onSettled: () => invalidatePaths(queryClient, '/admin/inbox'),
  });
  const where = e.category
    ? m.inbox_resource_in({ category: categoryLabel(e.category) })
    : e.kind === 'manga'
      ? m.nav_manga()
      : m.nav_anime();
  const action = { anime: m.admin_import_anime, manga: m.manga_import_title, resource: m.admin_tab_resources }[
    e.kind
  ]();
  const details = [
    where,
    !e.isDir
      ? m.inbox_single_file()
      : e.more
        ? m.inbox_file_count_more({ count: e.files })
        : m.resource_file_count({ count: e.files }),
    e.more ? m.inbox_size_more({ size: formatBytes(e.size) }) : formatBytes(e.size),
    formatWhen(e.modifiedAt),
  ];

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-mono text-[14px] wrap-anywhere">{e.path}</span>
        <span className="text-[13px] text-subtle-foreground">
          <Facts items={details} />
        </span>
        {e.settling && <span className="text-[13px] text-primary">{m.inbox_settling()}</span>}
        {skip.isError && (
          <span role="alert" className="text-[13px] text-destructive">
            {errorMessage(skip.error)}
          </span>
        )}
      </div>
      {e.skipped ? (
        <Button
          size="sm"
          variant="ghost"
          disabled={skip.isPending}
          aria-label={m.common_action_for({ action: m.inbox_unskip(), name: e.path })}
          onClick={() => skip.mutate({ body: { path: e.path, skipped: false } })}
        >
          {m.inbox_unskip()}
        </Button>
      ) : (
        <>
          <Button
            size="sm"
            variant="ghost"
            disabled={skip.isPending}
            aria-label={m.common_action_for({ action: m.inbox_skip(), name: e.path })}
            onClick={() => skip.mutate({ body: { path: e.path, skipped: true } })}
          >
            {m.inbox_skip()}
          </Button>
          {e.settling ? (
            <Button size="sm" variant="outline" disabled>
              {action}
            </Button>
          ) : e.kind === 'manga' ? (
            <Link
              to="/admin/manga/import"
              search={{ source: e.source }}
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
            >
              {action}
            </Link>
          ) : e.kind === 'anime' ? (
            <Link
              to="/admin/anime/import"
              search={{ source: e.source }}
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
            >
              {action}
            </Link>
          ) : (
            <Link
              to="/admin/resources"
              search={{ source: e.source, category: e.category }}
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
            >
              {action}
            </Link>
          )}
        </>
      )}
    </li>
  );
}
