import { Link } from '@tanstack/react-router';
import { Check } from 'lucide-react';
import type { ShelfWork, WorkCard } from '@/api/client';
import { Badge } from '@/components/ui/badge';
import { Progress } from '@/components/ui/progress';
import { m } from '@/paraglide/messages';
import { cn } from 'cn';
import { Poster } from './Poster';
import { episodeSummary, watchState } from './progress';

type WorkTileProps = {
  /** A shelf's work also shows how far the user is through it. */
  work: WorkCard | ShelfWork;
  season?: string;
  /** A short note on the poster's corner, such as how many episodes are new. */
  badge?: string;
  className?: string;
};

/** A work on a shelf: its poster, lifted on hover, with its title under it. */
export function WorkTile({ work: w, season, badge, className }: WorkTileProps) {
  const state = 'watched' in w ? watchState(w) : undefined;
  return (
    <Link
      to="/works/$workId"
      params={{ workId: w.id }}
      className={cn('group relative flex min-w-0 flex-col gap-2.5 outline-none', className)}
    >
      <div className="relative transition duration-200 group-hover:-translate-y-1">
        <Poster
          workId={w.id}
          title={w.title}
          hasPoster={w.hasPoster}
          version={w.imageVersion}
          r18={w.r18}
          className="shadow-card ring-primary transition duration-200 group-hover:shadow-lift group-focus-visible:ring-2"
        >
          {state === 'watching' && 'watched' in w && (
            <Progress
              aria-label={m.anime_tile_progress({ watched: w.watched, available: w.available })}
              value={(w.watched / Math.max(1, w.available)) * 100}
              variant="scrim"
              className="absolute inset-x-0 bottom-0 rounded-none bg-scrim/40"
            />
          )}
        </Poster>
        {badge && <Badge className="absolute top-2 left-2 shadow-card">{badge}</Badge>}
        {state === 'done' && (
          <Badge variant="scrim" className="absolute top-2 right-2">
            <Check size={12} />
            {m.anime_watched()}
          </Badge>
        )}
      </div>
      <span className="flex flex-col gap-0.5 px-0.5">
        <span className="line-clamp-2 text-[14px] leading-snug font-semibold">{w.title}</span>
        <span className="text-[12px] text-subtle-foreground">
          {[season, episodeSummary(w)].filter(Boolean).join(m.common_title_separator())}
        </span>
      </span>
    </Link>
  );
}
