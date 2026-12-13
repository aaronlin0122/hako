import type { ReactNode } from 'react';
import { cn } from 'cn';
import { R18Image } from '@/components/ui/r18-image';
import { useBlurR18 } from '@/features/auth/blur';

type PosterProps = {
  workId: number;
  title: string;
  hasPoster: boolean;
  version: number;
  /** Whether the work is marked R18, its poster blurred if the viewer chose so. */
  r18: boolean;
  /** The poster as large as it comes; otherwise one scaled down for tiles. */
  full?: boolean;
  /** Where the poster is, when not at the work's own address. */
  src?: string;
  className?: string;
  /** Laid over the cover, inside its rounded corners. */
  children?: ReactNode;
};

/** A 2:3 cover; works without a poster show their title instead. */
export function Poster({ workId, title, hasPoster, version, r18, full, src, className, children }: PosterProps) {
  const blur = useBlurR18(r18);
  return (
    <div className={cn('relative aspect-[2/3] overflow-hidden rounded-lg bg-muted', className)}>
      {hasPoster ? (
        <R18Image
          blur={blur}
          src={src ?? `/api/anime/works/${workId}/poster?v=${version}${full ? '' : '&size=small'}`}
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
