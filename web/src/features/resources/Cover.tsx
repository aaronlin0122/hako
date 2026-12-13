import type { Category } from '@/api/client';
import { cn } from 'cn';
import { R18Image } from '@/components/ui/r18-image';
import { useBlurR18 } from '@/features/auth/blur';
import { AppWindow, BookOpen, Music, Package, type LucideIcon } from 'lucide-react';
import { categoryLabel } from './categories';

const icons: Record<Category, LucideIcon> = { software: AppWindow, book: BookOpen, music: Music, other: Package };

type CoverProps = {
  src: string | undefined;
  category: Category;
  /** Whether the resource is marked R18, its cover blurred if the viewer chose so. */
  r18: boolean;
  className?: string;
};

/**
 * A 16:10 cover image, or where there is none the category's icon and name;
 * a cover too narrow for the name shows the icon alone.
 */
export function Cover({ src, category, r18, className }: CoverProps) {
  const Icon = icons[category];
  const blur = useBlurR18(r18);
  return (
    <div className={cn('@container relative aspect-[16/10] overflow-hidden rounded-lg bg-muted', className)}>
      {src ? (
        <R18Image blur={blur} src={src} alt="" loading="lazy" className="size-full object-cover" />
      ) : (
        <div className="flex size-full flex-col items-center justify-center gap-2 text-lg font-semibold text-subtle-foreground">
          <Icon aria-hidden className="size-7 @max-[10rem]:size-6" strokeWidth={1.6} />
          <span className="@max-[10rem]:sr-only">{categoryLabel(category)}</span>
        </div>
      )}
    </div>
  );
}

/** A resource's cover as a small square in a list row, or where there is none its category's icon. */
export function CoverThumb({ src, category, r18, className }: CoverProps) {
  const Icon = icons[category];
  const blur = useBlurR18(r18);
  return (
    <span
      className={cn(
        'grid size-8 shrink-0 place-items-center overflow-hidden rounded-md bg-muted text-subtle-foreground',
        className,
      )}
    >
      {src ? (
        <R18Image blur={blur} src={src} alt="" loading="lazy" className="size-full object-cover" />
      ) : (
        <Icon aria-hidden className="size-1/2" strokeWidth={1.8} />
      )}
    </span>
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
