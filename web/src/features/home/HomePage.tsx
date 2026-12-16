import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { cloneElement, type ReactElement, type ReactNode } from 'react';
import type { User } from '@/api/client';
import { pageFrame } from '@/components/ui/page';
import { Row } from '@/components/ui/row';
import { useTitle } from '@/components/ui/use-title';
import { Poster } from '@/features/anime/Poster';
import { FileBrowser } from '@/features/files/FileBrowser';
import { Cover as SeriesCover } from '@/features/manga/Cover';
import { AlbumCover } from '@/features/music/AlbumCover';
import { categoryLabel } from '@/features/resources/categories';
import { CoverThumb, coverURL } from '@/features/resources/Cover';
import { m } from '@/paraglide/messages';
import { cn } from 'cn';
import { homeQueries } from './queries';

/** At most this many in the recent row. */
const recentShown = 16;

/** Every thumbnail in the row is the same square, whatever its area. */
const thumb = 'aspect-square w-full rounded-lg shadow-card transition duration-200 group-hover:shadow-lift';

type Recent = { key: string; at: number; tile: ReactNode };

/**
 * The way in, as a file drive: a row of what was added lately, from every
 * area the user may use, newest first; below it the library itself, one
 * folder at a time, for the admin, and a friend's own folder for a friend
 * who may upload.
 */
export function HomePage({ user, dir }: { user: User; dir: string }) {
  useTitle(m.nav_home());
  const q = homeQueries(user);
  const anime = useQuery({ ...q.anime, enabled: q.allowed.anime }).data;
  const manga = useQuery({ ...q.manga, enabled: q.allowed.manga }).data;
  const resources = useQuery({ ...q.resources, enabled: q.allowed.resources }).data?.resources;
  const albums = useQuery({ ...q.albums, enabled: q.allowed.music }).data;

  const recent: Recent[] = [
    ...(anime?.shelves.flatMap((s) => s.works) ?? []).map((w) => ({
      key: `a${w.id}`,
      at: w.addedAt * 1000,
      tile: (
        <RecentTile
          link={<Link to="/works/$workId" params={{ workId: w.id }} />}
          image={
            <Poster
              workId={w.id}
              title={w.title}
              hasPoster={w.hasPoster}
              version={w.imageVersion}
              r18={w.r18}
              className={thumb}
            />
          }
          kind={m.nav_anime()}
          title={w.title}
        />
      ),
    })),
    ...(manga?.series ?? []).map((s) => ({
      key: `m${s.id}`,
      at: s.addedAt * 1000,
      tile: (
        <RecentTile
          link={<Link to="/manga/$mangaId" params={{ mangaId: s.id }} />}
          image={<SeriesCover series={s} className={thumb} />}
          kind={m.nav_manga()}
          title={s.title}
        />
      ),
    })),
    ...(albums ?? []).map((a) => ({
      key: `u${a.id}`,
      at: Date.parse(a.createdAt),
      tile: (
        <RecentTile
          link={<Link to="/music/$albumId" params={{ albumId: a.id }} />}
          image={<AlbumCover album={a} className={thumb} />}
          kind={m.nav_music()}
          title={a.title}
        />
      ),
    })),
    ...(resources ?? []).map((r) => ({
      key: `r${r.id}`,
      at: Date.parse(r.publishedAt ?? r.createdAt),
      tile: (
        <RecentTile
          link={<Link to="/resources/$id" params={{ id: r.id }} />}
          image={<CoverThumb src={coverURL(r)} category={r.category} r18={r.r18} className={cn(thumb, 'size-auto')} />}
          kind={categoryLabel(r.category)}
          title={r.title}
        />
      ),
    })),
  ]
    .sort((a, b) => b.at - a.at)
    .slice(0, recentShown);

  const loading =
    (q.allowed.anime && !anime) ||
    (q.allowed.manga && !manga) ||
    (q.allowed.resources && !resources) ||
    (q.allowed.music && !albums);
  const admin = user.role === 'admin';
  // A friend who may upload has a folder of their own, their uploads in it.
  const own = !admin && user.permissions.canUpload;
  // Down in a folder, the folder is what the page is about.
  const browsing = (admin || own) && dir !== '';

  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-10 pt-5 pb-24 md:pt-8')}>
      <h1 className="sr-only">{m.nav_home()}</h1>
      {!loading && recent.length === 0 && !admin && !own && (
        <div className="flex flex-col items-start gap-3 pt-14">
          <p className="text-[28px] font-bold">{m.home_nothing()}</p>
          <p className="max-w-[560px] leading-relaxed text-muted-foreground">{m.home_nothing_friend()}</p>
        </div>
      )}
      {!browsing && recent.length > 0 && (
        <Row title={m.home_recent()} className="gap-3 sm:gap-4">
          {recent.map((r) => (
            <div key={r.key} className="w-[28%] shrink-0 snap-start sm:w-[132px]">
              {r.tile}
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

type RecentTileProps = {
  /** The link the tile is, without children. */
  link: ReactElement<{ className?: string; children?: ReactNode }>;
  image: ReactNode;
  /** Which area it is from. */
  kind: string;
  title: string;
};

/** One thing added lately, whatever area it is from, as the same tile. */
function RecentTile({ link, image, kind, title }: RecentTileProps) {
  return cloneElement(link, {
    className: 'group flex min-w-0 flex-col gap-2 rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring',
    children: (
      <>
        <span className="block transition duration-200 group-hover:-translate-y-0.5">{image}</span>
        <span className="flex flex-col gap-0.5 px-0.5">
          <span className="line-clamp-2 text-[13px] leading-snug font-semibold">{title}</span>
          <span className="text-[12px] text-subtle-foreground">{kind}</span>
        </span>
      </>
    ),
  });
}
