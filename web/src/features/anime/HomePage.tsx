import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { $api, type ContinueItem, type Shelf as HomeShelf, type User } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Play, X } from 'lucide-react';
import { Progress } from '@/components/ui/progress';
import { Button } from '@/components/ui/button';
import { ParaglideMessage } from '@inlang/paraglide-js-react';
import { m } from '@/paraglide/messages';
import { Poster } from './Poster';
import { continueLabel, watchedFraction, watchState, type WatchState } from './progress';
import { seasonLabel } from './season';
import { WorkTile } from './WorkTile';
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
          <div className="-mx-5 flex snap-x gap-4 overflow-x-auto px-5 pb-2 [scrollbar-width:none] md:mx-0 md:px-0">
            {more.map((item) => (
              <ContinueCard key={item.episode.id} item={item} />
            ))}
          </div>
        </section>
      )}
      {data.recent.length > 0 && (
        <section className="flex flex-col gap-4">
          <h2 className="text-lg font-semibold">{m.anime_recent()}</h2>
          <div className="-mx-5 flex snap-x gap-3 overflow-x-auto px-5 pb-2 [scrollbar-width:none] sm:gap-5 md:mx-0 md:px-0">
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

/** The image behind an item: the work's backdrop, else the episode's still. */
function heroImage(item: ContinueItem): string | undefined {
  if (item.work.hasBackdrop) return `/api/anime/works/${item.work.id}/backdrop?v=${item.work.imageVersion}`;
  if (item.episode.thumbnail) return `/api/anime/episodes/${item.episode.id}/thumbnail`;
  return undefined;
}

/** The latest thing watched, large, over its backdrop. */
function Hero({ item }: { item: ContinueItem }) {
  const watch = { workId: item.work.id, episodeId: item.episode.id };
  const image = heroImage(item);
  return (
    <section
      aria-label={m.anime_continue()}
      className="relative isolate -mx-5 overflow-hidden bg-player-bg text-player-fg md:mx-0 md:rounded-2xl"
    >
      {image ? (
        <img src={image} alt="" className="absolute inset-0 -z-10 size-full object-cover opacity-70" />
      ) : (
        <div aria-hidden className="absolute inset-0 -z-10 scale-125 opacity-70 blur-3xl saturate-150">
          <Poster
            workId={item.work.id}
            title=""
            hasPoster={item.work.hasPoster}
            version={item.work.imageVersion}
            className="size-full rounded-none"
          />
        </div>
      )}
      <div aria-hidden className="absolute inset-0 -z-10 bg-linear-to-t from-scrim/90 via-scrim/45 to-scrim/10" />
      <div aria-hidden className="absolute inset-0 -z-10 hidden bg-linear-to-r from-scrim/70 to-transparent md:block" />
      <div className="flex min-h-[340px] items-end gap-8 p-6 md:min-h-[420px] md:p-10">
        <Poster
          workId={item.work.id}
          title={item.work.title}
          hasPoster={item.work.hasPoster}
          version={item.work.imageVersion}
          className="hidden w-[150px] shrink-0 shadow-lift lg:block"
        />
        <div className="flex max-w-[620px] flex-col gap-3">
          <span className="text-[12px] font-semibold tracking-[0.12em] text-on-scrim/70">{m.anime_continue()}</span>
          <h1 className="text-[30px] leading-tight font-bold md:text-[42px]">{item.work.title}</h1>
          <span className="flex flex-col gap-0.5">
            <span className="text-[15px] text-on-scrim/80">
              {continueLabel(item.episode.number, item.position, item.duration)}
            </span>
            {item.episode.title && (
              <span className="line-clamp-1 text-[14px] text-on-scrim/65">{item.episode.title}</span>
            )}
          </span>
          {item.position > 0 && (
            <Progress
              aria-label={m.common_watch_progress()}
              value={watchedFraction(item.position, item.duration) * 100}
              className="max-w-[300px] bg-on-scrim/25"
            />
          )}
          <div className="mt-2 flex flex-wrap gap-2.5">
            <Link
              to="/watch/$workId/$episodeId"
              params={watch}
              className="flex items-center gap-2 rounded-full bg-on-scrim px-5 py-2.5 font-semibold text-scrim transition hover:bg-on-scrim/90"
            >
              <Play size={16} fill="currentColor" />
              {item.position > 0 ? m.anime_play_resume() : m.anime_play_start()}
            </Link>
            <Link
              to="/works/$workId"
              params={{ workId: watch.workId }}
              className="rounded-full bg-on-scrim/15 px-5 py-2.5 font-medium backdrop-blur transition hover:bg-on-scrim/25"
            >
              {m.anime_work_page()}
            </Link>
            <HideButton
              workId={item.work.id}
              className="font-normal text-on-scrim/70 hover:bg-on-scrim/10 hover:text-on-scrim"
            >
              {m.anime_continue_hide()}
            </HideButton>
          </div>
        </div>
      </div>
    </section>
  );
}

/** Takes a work out of continue watching until it is watched again. */
type HideButtonProps = {
  workId: number;
  className: string;
  label?: string;
  size?: 'icon-sm';
  children: ReactNode;
};

function HideButton({ workId, className, label, size, children }: HideButtonProps) {
  const queryClient = useQueryClient();
  const hide = $api.useMutation('post', '/anime/works/{id}/hide-from-continue', {
    onSuccess: () => invalidatePaths(queryClient, '/anime'),
  });
  return (
    <Button
      variant="ghost"
      size={size}
      aria-label={label}
      title={m.anime_continue_hide_hint()}
      disabled={hide.isPending}
      onClick={() => hide.mutate({ params: { path: { id: workId } } })}
      className={className}
    >
      {children}
    </Button>
  );
}

/** Another place to pick up from: its still, where it stops, how far along. */
function ContinueCard({ item }: { item: ContinueItem }) {
  const image = heroImage(item);
  // The remove button sits beside the link, not in it.
  return (
    <div className="group relative w-[260px] shrink-0 snap-start">
      <ContinueLink item={item} image={image} />
      <HideButton
        workId={item.work.id}
        label={m.anime_continue_hide()}
        size="icon-sm"
        className="absolute top-2 right-2 bg-scrim/60 p-0 text-on-scrim opacity-0 backdrop-blur group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-scrim/80 hover:text-on-scrim [@media(hover:none)]:opacity-100"
      >
        <X size={14} />
      </HideButton>
    </div>
  );
}

function ContinueLink({ item, image }: { item: ContinueItem; image: string | undefined }) {
  return (
    <Link
      to="/watch/$workId/$episodeId"
      params={{ workId: item.work.id, episodeId: item.episode.id }}
      className="flex flex-col gap-2"
    >
      <div className="relative aspect-video overflow-hidden rounded-xl bg-muted shadow-card">
        {image ? (
          <img
            src={image}
            alt=""
            loading="lazy"
            className="size-full object-cover transition group-hover:scale-[1.03]"
          />
        ) : (
          // The poster, over a blur of itself that fills the frame as the hero's does.
          <div className="relative isolate grid size-full place-items-center">
            <div aria-hidden className="absolute inset-0 -z-10 scale-125 opacity-60 blur-2xl saturate-150">
              <Poster
                workId={item.work.id}
                title=""
                hasPoster={item.work.hasPoster}
                version={item.work.imageVersion}
                className="size-full rounded-none"
              />
            </div>
            <Poster
              workId={item.work.id}
              title={item.work.title}
              hasPoster={item.work.hasPoster}
              version={item.work.imageVersion}
              className="h-[84%] shadow-card"
            />
          </div>
        )}
        <span className="absolute inset-0 grid place-items-center bg-scrim/0 transition group-hover:bg-scrim/30">
          <span className="grid size-11 place-items-center rounded-full bg-on-scrim/90 text-scrim opacity-0 transition group-hover:opacity-100">
            <Play size={18} fill="currentColor" />
          </span>
        </span>
        {item.position > 0 && (
          <Progress
            aria-label={m.common_watch_progress()}
            value={watchedFraction(item.position, item.duration) * 100}
            className="absolute inset-x-0 bottom-0 rounded-none bg-scrim/40"
          />
        )}
      </div>
      <span className="truncate font-semibold">{item.work.title}</span>
      <span className="-mt-1.5 text-[12px] text-subtle-foreground">
        {continueLabel(item.episode.number, item.position, item.duration)}
      </span>
    </Link>
  );
}
