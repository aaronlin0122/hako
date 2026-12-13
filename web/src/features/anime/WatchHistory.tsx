import { useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import type { HistoryItem } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Facts } from '@/components/ui/facts';
import { Progress } from '@/components/ui/progress';
import { formatClock, formatEpisode, formatWhen } from '@/lib/format';
import { pageTitle } from '@/components/ui/headings';
import { m } from '@/paraglide/messages';
import { Poster } from './Poster';
import { R18Image } from '@/components/ui/r18-image';
import { useBlurR18 } from '@/features/auth/blur';
import { watchedFraction } from './progress';
import { historyQuery } from '@/features/account/queries';

const shownItems = 5;

/** The episodes the viewer watched lately, each a way back into it. */
export function WatchHistory() {
  const { data } = useSuspenseQuery(historyQuery);
  const [all, setAll] = useState(false);
  const items = data.items;
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h1 className={pageTitle}>{m.history_title()}</h1>
        <p className="text-subtle-foreground">{m.history_intro()}</p>
      </div>
      {items.length === 0 ? (
        <p className="text-muted-foreground">{m.history_empty()}</p>
      ) : (
        <Card render={<ul />} variant="list">
          {(all ? items : items.slice(0, shownItems)).map((h) => (
            <li key={h.episode.id}>
              <HistoryRow item={h} />
            </li>
          ))}
          {items.length > shownItems && (
            <li>
              <Button variant="ghost" onClick={() => setAll(!all)} className="h-12 w-full rounded-none">
                {all ? m.common_show_less() : m.history_all({ count: items.length })}
              </Button>
            </li>
          )}
        </Card>
      )}
    </section>
  );
}

function HistoryRow({ item }: { item: HistoryItem }) {
  const { work, episode } = item;
  const blur = useBlurR18(work.r18);
  return (
    <Link
      to="/watch/$workId/$episodeId"
      params={{ workId: work.id, episodeId: episode.id }}
      className="flex items-center gap-4 px-4 py-3 transition hover:bg-accent"
    >
      <div className="relative aspect-video w-24 shrink-0 overflow-hidden rounded-md bg-muted sm:w-28">
        {episode.thumbnail ? (
          <R18Image
            blur={blur}
            src={`/api/anime/episodes/${episode.id}/thumbnail`}
            alt=""
            loading="lazy"
            className="size-full object-cover"
          />
        ) : (
          <div className="grid size-full place-items-center">
            <Poster
              workId={work.id}
              title=""
              hasPoster={work.hasPoster}
              version={work.imageVersion}
              r18={work.r18}
              className="h-full rounded-none"
            />
          </div>
        )}
        {!item.finished && item.position > 0 && (
          <Progress
            aria-label={m.common_watch_progress()}
            value={watchedFraction(item.position, item.duration) * 100}
            variant="scrim"
            className="absolute inset-x-0 bottom-0 rounded-none bg-scrim/40"
          />
        )}
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate font-medium">{work.title}</span>
        <span className="truncate text-[13px] text-muted-foreground">
          {[formatEpisode(episode.number), episode.title].filter(Boolean).join(m.common_title_separator())}
        </span>
        <span className="text-[13px] text-subtle-foreground">
          <Facts
            items={[
              formatWhen(new Date(item.at).toISOString()),
              item.finished
                ? m.anime_watched()
                : item.position >= 1 && m.anime_watched_to({ time: formatClock(item.position) }),
            ]}
          />
        </span>
      </div>
    </Link>
  );
}
