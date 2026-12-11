import { cn } from '@/lib/cn';

type PosterProps = { workId: number; title: string; hasPoster: boolean; version: number; className?: string };

/** A 2:3 cover; works without a poster show their title instead. */
export function Poster({ workId, title, hasPoster, version, className }: PosterProps) {
  return (
    <div className={cn('aspect-[2/3] overflow-hidden rounded-lg bg-surface', className)}>
      {hasPoster ? (
        <img
          src={`/api/anime/works/${workId}/poster?v=${version}`}
          alt=""
          loading="lazy"
          className="size-full object-cover"
        />
      ) : (
        <div className="grid size-full place-items-center p-4 text-center text-fg-subtle">{title}</div>
      )}
    </div>
  );
}
