import { useSuspenseQuery } from '@tanstack/react-query';
import { useDeferredValue, useState } from 'react';
import { $api } from '@/api/client';
import { Input } from '@/components/ui/input';
import { Pills } from '@/components/ui/pills';
import { kindLabel, ShareTable, type ShareKind as Kind } from '@/features/shares/ShareTable';
import { m } from '@/paraglide/messages';
import { pageTitle } from '@/components/ui/headings';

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
        <h1 className={pageTitle}>{m.admin_tab_shares()}</h1>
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
            <ShareTable links={shown} showCreator />
          )}
        </>
      )}
    </div>
  );
}
