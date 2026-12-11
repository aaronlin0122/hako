import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { formatBytes, formatWhen } from '@/lib/format';
import { categoryLabel } from '@/features/resources/categories';
import type { components } from '@/api/schema.gen';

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
    <div className="flex max-w-[960px] flex-col gap-8">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold">待整理</h1>
        <p className="text-fg-subtle">
          直接放進媒體庫 anime 或 files 資料夾、還沒變成作品或資源的東西。整理時會移到正確的位置，不多佔空間。
        </p>
      </div>
      {waiting.length === 0 ? (
        <p className="py-8 text-fg-subtle">沒有要整理的東西。</p>
      ) : (
        <ul className="flex flex-col">
          {waiting.map((e) => (
            <Row key={e.path} e={e} />
          ))}
        </ul>
      )}
      {skipped.length > 0 && (
        <section className="flex flex-col gap-2">
          <button
            type="button"
            aria-expanded={showSkipped}
            onClick={() => setShowSkipped((v) => !v)}
            className="cursor-pointer self-start text-fg-muted hover:text-fg"
          >
            {showSkipped ? '收起' : '顯示'}已略過的 {skipped.length} 項
          </button>
          {showSkipped && (
            <ul className="flex flex-col">
              {skipped.map((e) => (
                <Row key={e.path} e={e} />
              ))}
            </ul>
          )}
        </section>
      )}
    </div>
  );
}

const linkButton =
  'inline-flex h-8 items-center rounded-lg border border-line bg-bg px-3 text-[13px] font-medium text-fg hover:bg-hover';

function Row({ e }: { e: Entry }) {
  const queryClient = useQueryClient();
  const skip = $api.useMutation('put', '/admin/inbox/skipped', {
    onSettled: () => invalidatePaths(queryClient, '/admin/inbox'),
  });
  const where = e.kind === 'anime' ? '動漫' : e.category ? `資源 · ${categoryLabel(e.category)}` : '資源';
  const details = [where, e.isDir ? `${e.files} 個檔案` : '單一檔案', formatBytes(e.size), formatWhen(e.modifiedAt)];

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line-soft py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-mono text-[14px] break-all">{e.path}</span>
        <span className="text-[13px] text-fg-subtle">{details.join(' · ')}</span>
        {e.settling && <span className="text-[13px] text-accent">還在變動，可能正在複製進來；等一分鐘再整理。</span>}
        {skip.isError && (
          <span role="alert" className="text-[13px] text-accent">
            {errorMessage(skip.error)}
          </span>
        )}
      </div>
      {e.skipped ? (
        <Button
          size="sm"
          variant="ghost"
          disabled={skip.isPending}
          onClick={() => skip.mutate({ body: { path: e.path, skipped: false } })}
        >
          不再略過
        </Button>
      ) : (
        <>
          <Button
            size="sm"
            variant="ghost"
            disabled={skip.isPending}
            onClick={() => skip.mutate({ body: { path: e.path, skipped: true } })}
          >
            略過
          </Button>
          {e.settling ? (
            <Button size="sm" variant="outline" disabled>
              {e.kind === 'anime' ? '匯入動漫' : '加入資源'}
            </Button>
          ) : e.kind === 'anime' ? (
            <Link to="/admin/import" search={{ source: e.source }} className={linkButton}>
              匯入動漫
            </Link>
          ) : (
            <Link to="/admin/resources" search={{ source: e.source, category: e.category }} className={linkButton}>
              加入資源
            </Link>
          )}
        </>
      )}
    </li>
  );
}
