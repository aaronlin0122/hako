import { ChevronLeft, ChevronRight, Download } from 'lucide-react';
import { useEffect, useRef } from 'react';
import type { ResourceFile } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { FilePath } from '@/components/ui/file-path';
import { useLast } from '@/lib/use-last';
import { m } from '@/paraglide/messages';

type ImageViewerProps = {
  /** The pictures of the resource, in list order. */
  images: ResourceFile[];
  /** The id of the one shown, or undefined while closed. */
  shown: number | undefined;
  onShow: (id: number | undefined) => void;
  href: (f: ResourceFile) => string;
};

/** A resource's pictures one at a time, ← and → to turn the page, as in an art book. */
export function ImageViewer({ images, shown, onShow, href }: ImageViewerProps) {
  // By id, not place: a picture uploaded or removed meanwhile does not swap the one shown.
  const current = images.find((f) => f.id === shown);
  const image = useLast(current);
  const index = images.findIndex((f) => f.id === image?.id);
  const at = (step: number) => (index < 0 ? undefined : images[(index + step + images.length) % images.length]);
  const go = (step: number) => {
    const to = at(step);
    if (to) onShow(to.id);
  };
  // A swipe across the picture turns the page on a phone.
  const swipeFrom = useRef<number>(undefined);

  // The next picture loads while this one is looked at.
  const after = images.length > 1 ? at(1) : undefined;
  const next = after && `${href(after)}?view=page`;
  useEffect(() => {
    if (next) new Image().src = next;
  }, [next]);

  return (
    <Dialog open={current !== undefined} onOpenChange={(open) => !open && onShow(undefined)}>
      <DialogContent
        className="gap-3 p-3 sm:max-w-[min(1200px,calc(100%-2rem))] sm:p-4"
        onKeyDown={(e) => {
          if (e.key === 'ArrowLeft') go(-1);
          else if (e.key === 'ArrowRight') go(1);
        }}
      >
        {image && (
          <>
            <DialogTitle className="min-w-0 pr-10 text-[15px] font-medium break-all">
              <FilePath name={image.name} />
            </DialogTitle>
            <img
              key={image.id}
              src={`${href(image)}?view=page`}
              alt={image.name}
              onPointerDown={(e) => {
                if (e.pointerType === 'touch') swipeFrom.current = e.clientX;
              }}
              onPointerUp={(e) => {
                const from = swipeFrom.current;
                swipeFrom.current = undefined;
                if (from !== undefined && Math.abs(e.clientX - from) > 50) go(e.clientX < from ? 1 : -1);
              }}
              className="mx-auto max-h-[calc(100dvh-10rem)] w-auto max-w-full touch-pan-y rounded-md object-contain select-none"
            />
            <div className="flex items-center gap-2">
              {images.length > 1 && (
                <>
                  <Button
                    variant="outline"
                    size="icon-sm"
                    onClick={() => go(-1)}
                    aria-label={m.resource_image_previous()}
                  >
                    <ChevronLeft />
                  </Button>
                  <Button variant="outline" size="icon-sm" onClick={() => go(1)} aria-label={m.resource_image_next()}>
                    <ChevronRight />
                  </Button>
                  <span className="text-[13px] text-subtle-foreground tabular-nums">
                    {m.resource_image_position({ index: index + 1, count: images.length })}
                  </span>
                </>
              )}
              <span className="flex-1" />
              <a href={href(image)} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                <Download />
                {m.resource_download()}
              </a>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
