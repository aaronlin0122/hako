import type { ReactNode } from 'react';
import { cn } from 'cn';

type PosterProps = {
  workId: number;
  title: string;
  hasPoster: boolean;
  version: number;
  /** The poster as large as it comes; otherwise one scaled down for tiles. */
  full?: boolean;
  className?: string;
  /** Laid over the cover, inside its rounded corners. */
  children?: ReactNode;
};

/** A 2:3 cover; works without a poster show their title instead. */
export function Poster({ workId, title, hasPoster, version, full, className, children }: PosterProps) {
  return (
    <div className={cn('relative aspect-[2/3] overflow-hidden rounded-lg bg-muted', className)}>
      {hasPoster ? (
        <img
          src={`/api/anime/works/${workId}/poster?v=${version}${full ? '' : '&size=small'}`}
          alt=""
          loading="lazy"
          className="size-full object-cover"
        />
      ) : (
        <div className="grid size-full place-items-center p-4 text-center text-subtle-foreground">{title}</div>
      )}
      {children}
    </div>
  );
}
