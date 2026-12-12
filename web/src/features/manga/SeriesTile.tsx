import { Link } from '@tanstack/react-router';
import { Check } from 'lucide-react';
import type { MangaCard, MangaShelfItem } from '@/api/client';
import { Badge } from '@/components/ui/badge';
import { Progress } from '@/components/ui/progress';
import { m } from '@/paraglide/messages';
import { cn } from 'cn';
import { Cover } from './Cover';

type SeriesTileProps = {
  /** A shelf's series also shows how far the user is through it. */
  series: MangaCard | MangaShelfItem;
  className?: string;
};

/** A series on a shelf: its cover, lifted on hover, with its title under it. */
export function SeriesTile({ series: s, className }: SeriesTileProps) {
  const read = 'read' in s ? s.read : 0;
  const done = s.volumes > 0 && read >= s.volumes;
  const reading = 'started' in s && s.started && !done;
  return (
    <Link
      to="/manga/$mangaId"
      params={{ mangaId: s.id }}
      className={cn('group relative flex min-w-0 flex-col gap-2.5 outline-none', className)}
    >
      <div className="relative transition duration-200 group-hover:-translate-y-1">
        <Cover
          series={s}
          className="shadow-card ring-primary transition duration-200 group-hover:shadow-lift group-focus-visible:ring-2"
        >
          {reading && (
            <Progress
              aria-label={m.manga_tile_progress({ read, count: s.volumes })}
              value={(read / Math.max(1, s.volumes)) * 100}
              variant="scrim"
              className="absolute inset-x-0 bottom-0 rounded-none bg-scrim/40"
            />
          )}
        </Cover>
        {done && (
          <Badge variant="scrim" className="absolute top-2 right-2">
            <Check size={12} />
            {m.manga_finished()}
          </Badge>
        )}
      </div>
      <span className="flex flex-col gap-0.5 px-0.5">
        <span className="line-clamp-2 text-[14px] leading-snug font-semibold">{s.title}</span>
        <span className="line-clamp-1 text-[12px] text-subtle-foreground">
          {reading
            ? m.manga_read_count({ read, count: s.volumes })
            : [s.authors, m.manga_volume_count({ count: s.volumes })].filter(Boolean).join(m.common_title_separator())}
        </span>
      </span>
    </Link>
  );
}
