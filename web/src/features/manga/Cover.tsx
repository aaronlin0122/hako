import type { ReactNode } from 'react';
import { cn } from 'cn';
import { R18Image } from '@/components/ui/r18-image';
import { useBlurR18 } from '@/features/auth/blur';

type CoverProps = {
  series: { id: number; title: string; hasCover: boolean; imageVersion: number; r18: boolean };
  /** Where the cover is, when not the series' own: through a share link. */
  src?: string;
  className?: string;
  /** Laid over the cover, inside its rounded corners. */
  children?: ReactNode;
};

/** A series' 2:3 cover; one without a cover shows its title instead. */
export function Cover({ series: s, src, className, children }: CoverProps) {
  const blur = useBlurR18(s.r18);
  return (
    <div className={cn('relative aspect-[2/3] overflow-hidden rounded-lg bg-muted', className)}>
      {s.hasCover ? (
        <R18Image
          blur={blur}
          src={src ?? `/api/manga/series/${s.id}/cover?v=${s.imageVersion}`}
          alt=""
          loading="lazy"
          className="size-full object-cover"
        />
      ) : (
        <div className="grid size-full place-items-center p-4 text-center text-subtle-foreground">{s.title}</div>
      )}
      {children}
    </div>
  );
}
