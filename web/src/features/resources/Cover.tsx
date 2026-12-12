import type { Category } from '@/api/client';
import { cn } from 'cn';
import { AppWindow, BookOpen, Music, Package, type LucideIcon } from 'lucide-react';
import { categoryLabel } from './categories';

const icons: Record<Category, LucideIcon> = { software: AppWindow, book: BookOpen, music: Music, other: Package };

type CoverProps = { src: string | undefined; category: Category; className?: string };

/**
 * A 16:10 cover image, or where there is none the category's icon and name;
 * a cover too narrow for the name shows the icon alone.
 */
export function Cover({ src, category, className }: CoverProps) {
  const Icon = icons[category];
  return (
    <div className={cn('@container aspect-[16/10] overflow-hidden rounded-lg bg-muted', className)}>
      {src ? (
        <img src={src} alt="" loading="lazy" className="size-full object-cover" />
      ) : (
        <div className="flex size-full flex-col items-center justify-center gap-2 text-lg font-semibold text-subtle-foreground">
          <Icon aria-hidden className="size-7 @max-[10rem]:size-6" strokeWidth={1.6} />
          <span className="@max-[10rem]:sr-only">{categoryLabel(category)}</span>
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
