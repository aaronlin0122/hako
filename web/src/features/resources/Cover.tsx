import type { Category } from '@/api/client';
import { cn } from '@/lib/cn';
import { categoryLabel } from './categories';

type CoverProps = { src: string | undefined; category: Category; className?: string };

/** A 16:10 cover image, or the category's name where there is none. */
export function Cover({ src, category, className }: CoverProps) {
  return (
    <div className={cn('aspect-[16/10] overflow-hidden rounded-lg bg-muted', className)}>
      {src ? (
        <img src={src} alt="" loading="lazy" className="size-full object-cover" />
      ) : (
        <div className="grid size-full place-items-center text-lg font-semibold text-subtle-foreground">
          {categoryLabel(category)}
        </div>
      )}
    </div>
  );
}

/**
 * The cover URL of a resource, changing whenever the resource does: scaled
 * down for a card, unless full.
 */
export function coverURL(r: { id: number; hasCover: boolean; updatedAt: string }, full?: 'full'): string | undefined {
  if (!r.hasCover) return undefined;
  return `/api/resources/${r.id}/cover?v=${encodeURIComponent(r.updatedAt)}${full ? '' : '&size=small'}`;
}
