import { Link } from '@tanstack/react-router';
import type { WorkCard } from '@/api/client';
import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/cn';
import { Poster } from './Poster';
import { episodeSummary } from './progress';

type WorkTileProps = {
  work: WorkCard;
  season?: string;
  /** A short note on the poster's corner, such as how many episodes are new. */
  badge?: string;
  className?: string;
};

/** A work on a shelf: its poster, lifted on hover, with its title under it. */
export function WorkTile({ work: w, season, badge, className }: WorkTileProps) {
  return (
    <Link
      to="/works/$workId"
      params={{ workId: w.id }}
      className={cn('group relative flex min-w-0 flex-col gap-2.5 outline-none', className)}
    >
      {badge && (
        <Badge className="absolute top-2 left-2 z-10 shadow-card transition duration-200 group-hover:-translate-y-1">
          {badge}
        </Badge>
      )}
      <Poster
        workId={w.id}
        title={w.title}
        hasPoster={w.hasPoster}
        version={w.imageVersion}
        className="shadow-card ring-primary transition duration-200 group-hover:-translate-y-1 group-hover:shadow-lift group-focus-visible:ring-2"
      />
      <span className="flex flex-col gap-0.5 px-0.5">
        <span className="line-clamp-2 text-[14px] leading-snug font-semibold">{w.title}</span>
        <span className="text-[12px] text-subtle-foreground">
          {season ? `${season} · ${episodeSummary(w)}` : episodeSummary(w)}
        </span>
      </span>
    </Link>
  );
}
