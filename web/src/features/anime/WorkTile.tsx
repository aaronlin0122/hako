import { Link } from '@tanstack/react-router';
import type { WorkCard } from '@/api/client';
import { Poster } from './Poster';
import { episodeSummary } from './progress';

/** A work on a shelf: its poster, lifted on hover, with its title under it. */
export function WorkTile({ work: w, season }: { work: WorkCard; season?: string }) {
  return (
    <Link to="/works/$workId" params={{ workId: w.id }} className="group flex min-w-0 flex-col gap-2.5 outline-none">
      <Poster
        workId={w.id}
        title={w.title}
        hasPoster={w.hasPoster}
        version={w.imageVersion}
        className="shadow-card ring-accent transition duration-200 group-hover:-translate-y-1 group-hover:shadow-lift group-focus-visible:ring-2"
      />
      <span className="flex flex-col gap-0.5 px-0.5">
        <span className="line-clamp-2 text-[14px] leading-snug font-semibold">{w.title}</span>
        <span className="text-[12px] text-fg-subtle">
          {season ? `${season} · ${episodeSummary(w)}` : episodeSummary(w)}
        </span>
      </span>
    </Link>
  );
}
