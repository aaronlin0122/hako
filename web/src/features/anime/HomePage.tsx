import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, type ContinueItem, type User } from '@/api/client';
import { Poster } from './Poster';
import { seasonLabel } from './season';
import { ProgressBar } from '@/components/ui/progress-bar';
import { continueLabel, episodeSummary, watchedFraction } from './progress';
import { ParaglideMessage } from '@inlang/paraglide-js-react';
import { m } from '@/paraglide/messages';

/** The bookshelf: where you left off, then one shelf per broadcast season. */
export function HomePage({ user }: { user: User }) {
  const { data } = $api.useSuspenseQuery('get', '/anime/home');

  if (data.shelves.length === 0) {
    return (
      <main className="mx-auto flex max-w-[1240px] flex-col gap-3 px-6 pt-16 pb-24 md:px-12">
        <h1 className="text-[28px] font-bold">{m.home_empty_title()}</h1>
        {user.role === 'admin' ? (
          <p className="max-w-[560px] leading-relaxed text-fg-muted">
            <ParaglideMessage
              message={m.home_empty_admin}
              markup={{
                link: ({ children }) => (
                  <Link to="/admin/anime/import" className="mx-1 underline underline-offset-4 hover:text-fg">
                    {children}
                  </Link>
                ),
              }}
            />
          </p>
        ) : (
          <p className="text-fg-muted">{m.home_empty_friend()}</p>
        )}
      </main>
    );
  }

  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-16 px-6 pt-6 pb-24 md:px-12">
      {data.continue.length > 0 && <ContinueWatching items={data.continue} />}
      {data.shelves.map((shelf) => (
        <section key={shelf.key || 'other'} className="flex flex-col gap-[18px]">
          <div className="flex items-baseline gap-3 border-b border-line pb-2.5">
            <h2 className="text-xl font-semibold">{seasonLabel(shelf.key)}</h2>
            <span className="text-fg-subtle">{m.anime_work_count({ count: shelf.works.length })}</span>
          </div>
          <div className="-mx-1 flex gap-6 overflow-x-auto px-1 pb-1 [scrollbar-width:none]">
            {shelf.works.map((w) => (
              <Link
                key={w.id}
                to="/works/$workId"
                params={{ workId: w.id }}
                className="group flex w-[196px] shrink-0 flex-col gap-2.5"
              >
                <Poster
                  workId={w.id}
                  title={w.title}
                  hasPoster={w.hasPoster}
                  version={w.imageVersion}
                  className="transition-transform group-hover:-translate-y-[3px]"
                />
                <span className="text-[15px] font-semibold">{w.title}</span>
                <span className="-mt-1.5 text-[13px] text-fg-subtle">{episodeSummary(w)}</span>
              </Link>
            ))}
          </div>
        </section>
      ))}
    </main>
  );
}

function ContinueWatching({ items }: { items: ContinueItem[] }) {
  const [index, setIndex] = useState(0);
  const item = items[Math.min(index, items.length - 1)];
  if (!item) return null;
  const step = (d: number) => setIndex((i) => (i + d + items.length) % items.length);
  const watch = { workId: item.work.id, episodeId: item.episode.id };

  return (
    <section aria-label={m.anime_continue()} className="flex flex-wrap items-center gap-12">
      <div className="flex flex-[1_1_340px] flex-col gap-3.5">
        <span className="text-[13px] tracking-[0.04em] text-fg-subtle">
          {m.anime_continue()}
          {items.length > 1 && ` · ${index + 1} / ${items.length}`}
        </span>
        <h1 className="text-[44px] leading-[1.15] font-bold tracking-[-0.01em]">{item.work.title}</h1>
        <span className="text-[15px] text-fg-muted">
          {continueLabel(item.episode.number, item.position, item.duration)}
        </span>
        <ProgressBar value={watchedFraction(item.position, item.duration)} className="max-w-[320px]" />
        <div className="mt-2 flex gap-2.5">
          <Link
            to="/watch/$workId/$episodeId"
            params={watch}
            className="rounded-lg bg-primary px-[18px] py-2.5 font-medium text-on-primary hover:opacity-90"
          >
            {item.position > 0 ? m.anime_play_resume() : m.anime_play_start()}
          </Link>
          <Link
            to="/works/$workId"
            params={{ workId: watch.workId }}
            className="rounded-lg px-3.5 py-2.5 hover:bg-hover"
          >
            {m.anime_work_page()}
          </Link>
        </div>
        {items.length > 1 && (
          <div className="mt-3 flex gap-1.5">
            <RoundButton label={m.anime_prev()} onClick={() => step(-1)} path="M15 5l-7 7 7 7" />
            <RoundButton label={m.anime_next()} onClick={() => step(1)} path="M9 5l7 7-7 7" />
          </div>
        )}
      </div>
      <Link
        to="/works/$workId"
        params={{ workId: watch.workId }}
        aria-hidden
        tabIndex={-1}
        className="grid aspect-video flex-[1.6_1_480px] place-items-center overflow-hidden rounded-xl bg-surface"
      >
        {item.episode.thumbnail ? (
          <img src={`/api/anime/episodes/${item.episode.id}/thumbnail`} alt="" className="size-full object-cover" />
        ) : (
          <Poster
            workId={item.work.id}
            title={item.work.title}
            hasPoster={item.work.hasPoster}
            version={item.work.imageVersion}
            className="h-[86%]"
          />
        )}
      </Link>
    </section>
  );
}

function RoundButton({ label, onClick, path }: { label: string; onClick: () => void; path: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      className="grid size-9 cursor-pointer place-items-center rounded-full border border-line hover:bg-hover"
    >
      <svg
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        aria-hidden
      >
        <path d={path} />
      </svg>
    </button>
  );
}
