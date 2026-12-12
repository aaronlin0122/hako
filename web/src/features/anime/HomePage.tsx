import { Link } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { $api, type Shelf as HomeShelf, type User } from '@/api/client';
import { ParaglideMessage } from '@inlang/paraglide-js-react';
import { m } from '@/paraglide/messages';
import { watchState, type WatchState } from './progress';
import { seasonLabel } from './season';
import { WorkTile } from './WorkTile';
import { ContinueCard, Hero } from './ContinueWatching';
import { Pills } from '@/components/ui/pills';

const page = 'mx-auto flex max-w-[1320px] flex-col px-5 md:px-10';

type HomePageProps = {
  user: User;
  /** Which of the earlier works to show by how far the user is through them; all when undefined. */
  show: WatchState | undefined;
  onShow: (show: WatchState | undefined) => void;
};

/** Where you left off, what is new, then one shelf per broadcast season. */
export function HomePage({ user, show, onShow }: HomePageProps) {
  const { data } = $api.useSuspenseQuery('get', '/anime/home');

  if (data.shelves.length === 0) {
    return (
      <main className={`${page} items-start gap-3 pt-20 pb-24`}>
        <h1 className="text-[28px] font-bold">{m.home_empty_title()}</h1>
        {user.role === 'admin' ? (
          <p className="max-w-[560px] leading-relaxed text-muted-foreground">
            <ParaglideMessage
              message={m.home_empty_admin}
              markup={{
                link: ({ children }) => (
                  <Link to="/admin/anime/import" className="mx-1 text-primary underline underline-offset-4">
                    {children}
                  </Link>
                ),
              }}
            />
          </p>
        ) : (
          <p className="text-muted-foreground">{m.home_empty_friend()}</p>
        )}
      </main>
    );
  }

  const [first, ...more] = data.continue;
  // The newest season on a shelf of its own; the rest together, newest first.
  const [latest, ...older] = data.shelves;
  return (
    <main className={`${page} gap-12 pt-5 pb-24 md:pt-8`}>
      {first && <Hero item={first} />}
      {more.length > 0 && (
        <section className="flex flex-col gap-4">
          <h2 className="text-lg font-semibold">{m.anime_continue()}</h2>
          <div className="-mx-5 flex snap-x gap-4 overflow-x-auto scroll-px-5 px-5 pb-2 [scrollbar-width:none] md:mx-0 md:scroll-px-0 md:px-0">
            {more.map((item) => (
              <ContinueCard key={item.episode.id} item={item} />
            ))}
          </div>
        </section>
      )}
      {data.recent.length > 0 && (
        <section className="flex flex-col gap-4">
          <h2 className="text-lg font-semibold">{m.anime_recent()}</h2>
          <div className="-mx-5 flex snap-x gap-3 overflow-x-auto scroll-px-5 px-5 pb-2 [scrollbar-width:none] sm:gap-5 md:mx-0 md:scroll-px-0 md:px-0">
            {data.recent.map((r) => (
              <WorkTile
                key={r.work.id}
                work={r.work}
                badge={m.anime_recent_new({ count: r.newEpisodes })}
                className="w-[30%] shrink-0 snap-start sm:w-[160px]"
              />
            ))}
          </div>
        </section>
      )}
      {latest && (
        <Shelf title={seasonLabel(latest.key)} count={latest.works.length}>
          {latest.works.map((w) => (
            <WorkTile key={w.id} work={w} />
          ))}
        </Shelf>
      )}
      {older.length > 0 && <EarlierShelf shelves={older} show={show} onShow={onShow} />}
    </main>
  );
}

/** Every season but the newest, together, with a filter by how far the user is through each work. */
function EarlierShelf({
  shelves,
  show,
  onShow,
}: {
  shelves: HomeShelf[];
  show: WatchState | undefined;
  onShow: (show: WatchState | undefined) => void;
}) {
  const works = shelves.flatMap((shelf) => shelf.works.map((w) => ({ w, season: shelf.key, state: watchState(w) })));
  const count = (state: WatchState) => works.filter((x) => x.state === state).length;
  const shown = show ? works.filter((x) => x.state === show) : works;
  return (
    <Shelf
      title={m.anime_earlier()}
      count={works.length}
      filter={
        <Pills
          label={m.anime_filter()}
          options={[
            { value: undefined, label: m.common_all(), count: works.length },
            { value: 'unwatched' as const, label: m.anime_filter_unwatched(), count: count('unwatched') },
            { value: 'watching' as const, label: m.anime_filter_watching(), count: count('watching') },
            { value: 'done' as const, label: m.anime_filter_done(), count: count('done') },
          ]}
          value={show}
          onChange={onShow}
          className="flex-wrap"
        />
      }
    >
      {shown.length === 0 ? (
        <p className="col-span-full text-[14px] text-muted-foreground">{m.anime_filter_none()}</p>
      ) : (
        shown.map(({ w, season }) => <WorkTile key={w.id} work={w} season={seasonLabel(season)} />)
      )}
    </Shelf>
  );
}

function Shelf({
  title,
  count,
  filter,
  children,
}: {
  title: string;
  count: number;
  filter?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
        <div className="flex items-baseline gap-3">
          <h2 className="text-lg font-semibold">{title}</h2>
          <span className="text-[13px] text-subtle-foreground">{m.anime_work_count({ count })}</span>
        </div>
        {filter}
      </div>
      <div className="grid grid-cols-3 gap-x-3 gap-y-6 sm:grid-cols-[repeat(auto-fill,minmax(160px,1fr))] sm:gap-x-5">
        {children}
      </div>
    </section>
  );
}
