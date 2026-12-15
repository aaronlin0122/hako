import { useState } from 'react';
import { $api, errorMessage, type BangumiBook } from '@/api/client';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { formatMonth } from '@/lib/format';
import { m } from '@/paraglide/messages';

/** A Bangumi book, or a series known only by the title typed for it (id 0). */
export type Book = Pick<BangumiBook, 'id' | 'title' | 'imageUrl' | 'date' | 'volumes' | 'authors'>;

/** Step 2: search Bangumi's books and pick the series, or name it by hand. */
export function ChooseBook({
  initialKeyword = '',
  onChoose,
}: {
  /** Searched at once: made from the name of what is being imported. */
  initialKeyword?: string;
  onChoose: (book: Book) => void;
}) {
  // A folder name can run past what the search takes.
  const [text, setText] = useState(initialKeyword.slice(0, 200));
  const [query, setQuery] = useState(initialKeyword.slice(0, 200));
  const results = $api.useQuery(
    'get',
    '/admin/manga/search',
    { params: { query: { q: query } } },
    { enabled: query.length > 0, staleTime: 5 * 60_000 },
  );
  const byHand = () => onChoose({ id: 0, title: text.trim(), imageUrl: '', date: '', volumes: 0, authors: [] });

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
          label={m.manga_import_search_label()}
          hint={m.import_search_hint()}
          autoFocus
          maxLength={200}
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
                    r.authors.join(m.list_separator()),
                    formatMonth(r.date),
                    r.volumes > 0 ? m.manga_volume_count({ count: r.volumes }) : '',
                    r.series ? '' : m.manga_import_single_volume(),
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
      <div className="flex flex-wrap items-center gap-3 border-t border-border-soft pt-5">
        <span className="text-[14px] text-muted-foreground">{m.manga_import_by_hand_hint()}</span>
        <Button variant="outline" size="sm" disabled={!text.trim()} onClick={byHand}>
          {m.manga_import_by_hand({ title: text.trim() })}
        </Button>
      </div>
    </div>
  );
}
