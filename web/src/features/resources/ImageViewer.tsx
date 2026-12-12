import { ChevronLeft, ChevronRight, Download, ZoomIn, ZoomOut } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { ResourceFile } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { FilePath } from '@/components/ui/file-path';
import { useLast } from '@/lib/use-last';
import { cn } from 'cn';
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
  // A swipe across the picture turns the page on a phone; a double tap zooms.
  const touch = useRef<{ x: number; y: number; at: number }>(undefined);
  const lastTap = useRef<{ x: number; y: number; at: number }>(undefined);
  const lastPointer = useRef<string>(undefined);

  // Zoomed to the picture's own size, centred on the point asked for, as
  // fractions of the picture; turning the page goes back to fitting it.
  const [zoom, setZoom] = useState<{ id: number; x: number; y: number }>();
  const zoomed = image !== undefined && zoom?.id === image.id;
  // The id of a picture shown smaller than it is, which zooming makes larger.
  const [shrunk, setShrunk] = useState<number>();
  const box = useRef<HTMLDivElement>(null);
  const toggleZoom = (x = 0.5, y = 0.5) => setZoom(zoomed || !image ? undefined : { id: image.id, x, y });
  useLayoutEffect(() => {
    const el = box.current;
    const img = el?.querySelector('img');
    if (!zoomed || !el || !img) return;
    el.scrollLeft = zoom.x * img.naturalWidth - el.clientWidth / 2;
    el.scrollTop = zoom.y * img.naturalHeight - el.clientHeight / 2;
  }, [zoomed, zoom]);
  // Dragged with the mouse while zoomed, as a hand moves a print.
  const drag = useRef<{ x: number; y: number; left: number; top: number }>(undefined);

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
            <div
              ref={box}
              className={cn(
                'max-h-[calc(100dvh-10rem)] min-h-0 rounded-md',
                zoomed && 'cursor-grab touch-manipulation overflow-auto overscroll-contain active:cursor-grabbing',
              )}
              onPointerDown={(e) => {
                lastPointer.current = e.pointerType;
                if (e.pointerType === 'touch') {
                  touch.current = { x: e.clientX, y: e.clientY, at: e.timeStamp };
                } else if (zoomed && e.button === 0) {
                  e.preventDefault();
                  drag.current = {
                    x: e.clientX,
                    y: e.clientY,
                    left: e.currentTarget.scrollLeft,
                    top: e.currentTarget.scrollTop,
                  };
                  e.currentTarget.setPointerCapture(e.pointerId);
                }
              }}
              onPointerMove={(e) => {
                const from = drag.current;
                if (!from) return;
                e.currentTarget.scrollLeft = from.left - (e.clientX - from.x);
                e.currentTarget.scrollTop = from.top - (e.clientY - from.y);
              }}
              onPointerUp={(e) => {
                drag.current = undefined;
                const from = touch.current;
                touch.current = undefined;
                if (!from) return;
                const dx = e.clientX - from.x;
                if (!zoomed && Math.abs(dx) > 50) {
                  go(dx < 0 ? 1 : -1);
                  return;
                }
                if (Math.hypot(dx, e.clientY - from.y) > 10) return;
                const tap = { x: e.clientX, y: e.clientY, at: e.timeStamp };
                const last = lastTap.current;
                lastTap.current = tap;
                if (last && tap.at - last.at < 350 && Math.hypot(tap.x - last.x, tap.y - last.y) < 40) {
                  lastTap.current = undefined;
                  const r = (e.target as HTMLElement).getBoundingClientRect();
                  toggleZoom((tap.x - r.left) / r.width, (tap.y - r.top) / r.height);
                }
              }}
            >
              <img
                key={image.id}
                src={`${href(image)}?view=page`}
                alt={image.name}
                draggable={false}
                onLoad={(e) => {
                  const img = e.currentTarget;
                  if (img.naturalWidth > img.clientWidth + 1 || img.naturalHeight > img.clientHeight + 1)
                    setShrunk(image.id);
                }}
                onDoubleClick={(e) => {
                  // A double tap is told by its taps, as not every phone sends this.
                  if (lastPointer.current === 'touch') return;
                  const r = e.currentTarget.getBoundingClientRect();
                  toggleZoom((e.clientX - r.left) / r.width, (e.clientY - r.top) / r.height);
                }}
                className={cn(
                  'select-none',
                  zoomed
                    ? 'max-w-none'
                    : 'mx-auto max-h-[calc(100dvh-10rem)] w-auto max-w-full touch-pan-y rounded-md object-contain',
                  !zoomed && shrunk === image.id && 'cursor-zoom-in',
                )}
              />
            </div>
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
                    {m.resource_position({ index: index + 1, count: images.length })}
                  </span>
                </>
              )}
              <span className="flex-1" />
              {(zoomed || shrunk === image.id) && (
                <Button
                  variant="outline"
                  size="icon-sm"
                  onClick={() => toggleZoom()}
                  aria-pressed={zoomed}
                  aria-label={zoomed ? m.resource_image_fit() : m.resource_image_actual_size()}
                >
                  {zoomed ? <ZoomOut /> : <ZoomIn />}
                </Button>
              )}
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
