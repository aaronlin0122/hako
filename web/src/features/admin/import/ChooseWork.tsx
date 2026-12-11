import { useState } from 'react';
import { $api, errorMessage, type BangumiSubject } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatMonth } from '@/lib/format';

/** Step 1: search Bangumi and pick the work. */
export function ChooseWork({
  initialKeyword = '',
  onChoose,
}: {
  /** Searched at once, from the name of a folder in 待整理. */
  initialKeyword?: string;
  onChoose: (subject: BangumiSubject) => void;
}) {
  const [text, setText] = useState(initialKeyword);
  const [query, setQuery] = useState(initialKeyword);
  const results = $api.useQuery(
    'get',
    '/admin/anime/search',
    { params: { query: { q: query } } },
    { enabled: query.length > 0, staleTime: 5 * 60_000 },
  );

  return (
    <div className="flex max-w-[720px] flex-col gap-5">
      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setQuery(text.trim());
        }}
      >
        <Field
          label="在 Bangumi 搜尋作品"
          hint="中文、日文或英文名稱都可以。"
          autoFocus
          value={text}
          onValueChange={setText}
          className="flex-1"
        />
        <Button type="submit" className="mb-[22px] h-11">
          搜尋
        </Button>
      </form>

      {results.isFetching && <p className="text-fg-subtle">搜尋中…</p>}
      {results.isError && (
        <p role="alert" className="text-accent">
          {errorMessage(results.error)}
        </p>
      )}
      {results.data?.length === 0 && <p className="text-fg-subtle">找不到「{query}」，換個名稱試試。</p>}
      {results.data && results.data.length > 0 && (
        <ul className="flex flex-col">
          {results.data.map((r) => (
            <li key={r.id} className="flex items-center gap-4 border-b border-line-soft py-3">
              <div className="h-[72px] w-12 shrink-0 overflow-hidden rounded bg-surface">
                {r.imageUrl && (
                  <img
                    src={r.imageUrl}
                    alt=""
                    loading="lazy"
                    referrerPolicy="no-referrer"
                    className="size-full object-cover"
                  />
                )}
              </div>
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="font-medium">{r.title}</span>
                <span className="truncate text-[13px] text-fg-subtle">
                  {[
                    r.platform,
                    formatMonth(r.airDate),
                    r.episodes > 0 ? `${r.episodes} 集` : '',
                    r.originalTitle !== r.title ? r.originalTitle : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </div>
              <Button variant="outline" size="sm" onClick={() => onChoose(r)}>
                選擇
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
