import { useQuery } from '@tanstack/react-query';
import { pageFrame } from '@/components/ui/page';
import { cn } from 'cn';
import { Link } from '@tanstack/react-router';
import { ChevronRight, X } from 'lucide-react';
import { cloneElement, useState, type ReactElement, type ReactNode } from 'react';
import type { User } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { Row } from '@/components/ui/row';
import { useTitle } from '@/components/ui/use-title';
import { HideButton } from '@/features/anime/ContinueWatching';
import { continueLabel, watchedFraction } from '@/features/anime/progress';
import { Poster } from '@/features/anime/Poster';
import { WorkTile } from '@/features/anime/WorkTile';
import { Cover as SeriesCover } from '@/features/manga/Cover';
import { HideFromContinue, clearOfHide, hideCorner } from '@/features/manga/HideFromContinue';
import { SeriesTile } from '@/features/manga/SeriesTile';
import { pageLabel, volumeLabel } from '@/features/manga/volume';
import { categoryLabel } from '@/features/resources/categories';
import { CoverThumb, coverURL } from '@/features/resources/Cover';
import { hideReading, readingResources } from '@/features/resources/reading';
import { ResourceTile } from '@/features/resources/ResourcesPage';
import { formatPercent } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { FileBrowser } from '@/features/files/FileBrowser';
import { homeQueries } from './queries';

/** At most this many in each of the latest rows. */
const latestShown = 12;

/**
 * The way in: everything left part way, whether an episode, a volume or a
 * book, then the latest of each area the user may use, each with a way to
 * the whole area. Below them the admin has the library itself, one folder
 * at a time, and a friend who may upload their own folder in it.
 */
export function HomePage({ user, dir }: { user: User; dir: string }) {
  useTitle(m.nav_home());
  const q = homeQueries(user);
  const anime = useQuery({ ...q.anime, enabled: q.allowed.anime }).data;
  const manga = useQuery({ ...q.manga, enabled: q.allowed.manga }).data;
  const resources = useQuery({ ...q.resources, enabled: q.allowed.resources }).data?.resources;
  // Books left part way in this browser; read once, as the resources page does.
  const [reading, setReading] = useState(readingResources);
  const books = resources
    ? reading.flatMap(({ id, file, through }) =>
        resources.filter((r) => r.id === id && r.category === 'book').map((r) => ({ r, file, through })),
      )
    : [];

  const resume: ReactNode[] = [
    ...(anime?.continue ?? []).map((item) => (
      <ResumeCard
        key={`a${item.episode.id}`}
        link={<Link to="/watch/$workId/$episodeId" params={{ workId: item.work.id, episodeId: item.episode.id }} />}
        image={
          <Poster
            workId={item.work.id}
            title={item.work.title}
            hasPoster={item.work.hasPoster}
            version={item.work.imageVersion}
            r18={item.work.r18}
            className="w-full rounded-md"
          />
        }
        kind={m.nav_anime()}
        title={item.work.title}
        detail={continueLabel(item.episode.number, item.position, item.duration)}
        progress={watchedFraction(item.position, item.duration)}
        hide={
          <HideButton workId={item.work.id} label={m.anime_continue_hide()} size="icon-sm" className={hideCorner}>
            <X size={14} />
          </HideButton>
        }
      />
    )),
    ...(manga?.continue ?? []).map((item) => (
      <ResumeCard
        key={`m${item.volume.id}`}
        link={<Link to="/read/$volumeId" params={{ volumeId: item.volume.id }} />}
        image={<SeriesCover series={item.series} className="w-full rounded-md" />}
        kind={m.nav_manga()}
        title={item.series.title}
        detail={`${volumeLabel(item.volume)} · ${pageLabel(item.page, item.pages)}`}
        progress={item.page > 0 ? (item.page + 1) / Math.max(1, item.pages) : 0}
        hide={<HideFromContinue seriesId={item.series.id} className={hideCorner} />}
      />
    )),
    ...books.map(({ r, file, through }) => (
      <ResumeCard
        key={`r${r.id}`}
        link={<Link to="/resources/$id" params={{ id: r.id }} search={{ read: file }} />}
        image={
          <CoverThumb
            src={coverURL(r)}
            category={r.category}
            r18={r.r18}
            className="aspect-[2/3] size-auto w-full rounded-md"
          />
        }
        kind={categoryLabel(r.category)}
        title={r.title}
        detail={through === undefined ? '' : m.resource_read_through({ percent: formatPercent(through) })}
        progress={through ?? 0}
        hide={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={m.resource_continue_hide()}
            title={m.resource_continue_hide()}
            onClick={() => {
              hideReading(r.id);
              setReading(readingResources());
            }}
            className={hideCorner}
          >
            <X size={14} />
          </Button>
        }
      />
    )),
  ];

  const latestWorks = anime
    ? anime.recent.length > 0
      ? anime.recent.map((r) => ({ work: r.work, badge: m.anime_recent_new({ count: r.newEpisodes }) }))
      : anime.shelves.flatMap((s) => s.works).map((work) => ({ work, badge: undefined }))
    : [];
  const latestSeries = manga?.series ?? [];
  const latestResources = resources ?? [];
  const loading = (q.allowed.anime && !anime) || (q.allowed.manga && !manga) || (q.allowed.resources && !resources);
  const empty = resume.length + latestWorks.length + latestSeries.length + latestResources.length === 0;
  const admin = user.role === 'admin';
  // A friend who may upload has a folder of their own, their uploads in it.
  const own = !admin && user.permissions.canUpload;
  // Down in a folder, the library is what the page is about.
  const browsing = (admin || own) && dir !== '';

  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-12 pt-5 pb-24 md:pt-8')}>
      <h1 className="sr-only">{m.nav_home()}</h1>
      {!loading && empty && !admin && (
        <div className="flex flex-col items-start gap-3 pt-14">
          <p className="text-[28px] font-bold">{m.home_nothing()}</p>
          <p className="max-w-[560px] leading-relaxed text-muted-foreground">{m.home_nothing_friend()}</p>
        </div>
      )}
      {!browsing && resume.length > 0 && (
        <Row title={m.home_resume()} className="gap-4">
          {resume}
        </Row>
      )}
      {!browsing && latestWorks.length > 0 && (
        <Row title={m.home_latest_anime()} action={<SeeAll to="/anime" />} className="gap-3 sm:gap-5">
          {latestWorks.slice(0, latestShown).map(({ work, badge }) => (
            <WorkTile key={work.id} work={work} badge={badge} className="w-[30%] shrink-0 snap-start sm:w-[160px]" />
          ))}
        </Row>
      )}
      {!browsing && latestSeries.length > 0 && (
        <Row title={m.home_latest_manga()} action={<SeeAll to="/manga" />} className="gap-3 sm:gap-5">
          {latestSeries.slice(0, latestShown).map((s) => (
            <SeriesTile key={s.id} series={s} className="w-[30%] shrink-0 snap-start sm:w-[160px]" />
          ))}
        </Row>
      )}
      {!browsing && latestResources.length > 0 && (
        <Row title={m.home_latest_resources()} action={<SeeAll to="/resources" />} className="gap-3 sm:gap-5">
          {latestResources.slice(0, latestShown).map((r) => (
            <div key={r.id} className="w-[85%] shrink-0 snap-start sm:w-[260px]">
              <ResourceTile resource={r} isNew={false} />
            </div>
          ))}
        </Row>
      )}
      {admin && <FileBrowser dir={dir} />}
      {own && (
        <FileBrowser dir={dir} own={{ organize: user.permissions.canOrganize, trash: user.permissions.canTrash }} />
      )}
    </main>
  );
}

function SeeAll({ to }: { to: '/anime' | '/manga' | '/resources' }) {
  return (
    <Link
      to={to}
      className="flex items-center gap-0.5 text-[14px] text-subtle-foreground transition-colors hover:text-foreground pointer-coarse:min-h-tap"
    >
      {m.home_see_all()}
      <ChevronRight size={16} aria-hidden />
    </Link>
  );
}

type ResumeCardProps = {
  /** The link the card is, without children. */
  link: ReactElement<{ className?: string; children?: ReactNode }>;
  image: ReactNode;
  /** Which area it is from. */
  kind: string;
  title: string;
  detail: string;
  /** How far along, 0–1; no bar at 0. */
  progress: number;
  /** A button that takes it out of the row, if it can be. */
  hide?: ReactNode;
};

/** One thing to pick up, whatever area it is from, as the same card. */
function ResumeCard({ link, image, kind, title, detail, progress, hide }: ResumeCardProps) {
  const card = (
    <>
      <span className="w-[64px] shrink-0">{image}</span>
      <span className="flex min-w-0 flex-1 flex-col gap-1 py-0.5">
        <span className="text-[12px] text-subtle-foreground">{kind}</span>
        <span className={cn('line-clamp-2 leading-snug font-semibold', hide && clearOfHide)}>{title}</span>
        {detail && <span className="text-[13px] text-muted-foreground">{detail}</span>}
        {progress > 0 && <Progress aria-label={m.home_progress()} value={progress * 100} className="mt-auto h-1" />}
      </span>
    </>
  );
  // The remove button sits beside the link, not in it.
  return (
    <div className="group relative shrink-0 snap-start">
      {cloneElement(link, {
        className:
          'flex w-[280px] gap-3.5 rounded-xl border border-border-soft bg-card p-3 shadow-card transition hover:shadow-lift',
        children: card,
      })}
      {hide}
    </div>
  );
}
