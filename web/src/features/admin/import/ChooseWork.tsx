import { useState } from 'react';
import { $api, errorMessage, type BangumiSubject } from '@/api/client';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { formatMonth } from '@/lib/format';
import { m } from '@/paraglide/messages';

/** Step 2: search Bangumi and pick the work. */
export function ChooseWork({
  initialKeyword = '',
  onChoose,
}: {
  /** Searched at once: made from the name of the files being imported. */
  initialKeyword?: string;
  onChoose: (subject: BangumiSubject) => void;
}) {
  // A folder name can run past what the search takes.
  const [text, setText] = useState(initialKeyword.slice(0, 100));
  const [query, setQuery] = useState(initialKeyword.slice(0, 100));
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
          // The same words again, as after Bangumi failed to answer: ask again.
          if (text.trim() === query) void results.refetch();
          else setQuery(text.trim());
        }}
      >
        <TextField
          label={m.import_search_label()}
          hint={m.import_search_hint()}
          autoFocus
          maxLength={100}
          value={text}
          onValueChange={setText}
          className="flex-1"
        />
        <Button type="submit" className="mb-[22px] h-11">
          {m.common_search()}
        </Button>
      </form>

      {results.isFetching && <p className="text-subtle-foreground">{m.common_searching()}</p>}
      {results.isError && (
        <p role="alert" className="text-destructive">
          {errorMessage(results.error)}
        </p>
      )}
      {results.data?.length === 0 && <p className="text-subtle-foreground">{m.import_search_empty({ query })}</p>}
      {results.data && results.data.length > 0 && (
        <ul className="flex flex-col">
          {results.data.map((r) => (
            <li key={r.id} className="flex items-center gap-4 border-b border-border-soft py-3">
              <div className="h-[72px] w-12 shrink-0 overflow-hidden rounded bg-muted">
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
                <span className="truncate text-[13px] text-subtle-foreground">
                  {[
                    r.platform,
                    formatMonth(r.airDate),
                    r.episodes > 0 ? m.anime_episodes({ count: r.episodes }) : '',
                    r.originalTitle !== r.title ? r.originalTitle : '',
                  ]
                    .filter(Boolean)
                    .join(m.common_title_separator())}
                </span>
              </div>
              <Button variant="outline" size="sm" onClick={() => onChoose(r)}>
                {m.import_choose()}
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
