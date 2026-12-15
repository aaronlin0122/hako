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
  /** Whether the viewer may save the original. */
  canDownload: boolean;
};

/** A resource's pictures one at a time, ← and → to turn the page, as in an art book. */
export function ImageViewer({ images, shown, onShow, href, canDownload }: ImageViewerProps) {
  // By id, not place: a picture uploaded or removed meanwhile does not swap the one shown.
  const current = images.find((f) => f.id === shown);
  const image = useLast(current);
  const index = images.findIndex((f) => f.id === image?.id);
  const at = (step: number) => (index < 0 ? undefined : images[(index + step + images.length) % images.length]);
  const go = (step: number) => {
    const to = at(step);
    setZoom(undefined);
    if (to) onShow(to.id);
  };
  const close = () => {
    setZoom(undefined);
    onShow(undefined);
  };
  // A swipe across the picture turns the page on a phone; a double tap
  // zooms. A second finger (a pinch) is neither.
  const touch = useRef<{ id: number; x: number; y: number; at: number }>(undefined);
  const fingers = useRef(new Set<number>());
  const lastTap = useRef<{ x: number; y: number; at: number }>(undefined);
  const lastPointer = useRef<string>(undefined);

  // Zoomed to the picture's own size, centred on the point asked for, as
  // fractions of the picture; turning the page goes back to fitting it.
  const [zoom, setZoom] = useState<{ id: number; x: number; y: number }>();
  const zoomed = image !== undefined && zoom?.id === image.id;
  // The id of a picture shown smaller than it is, which zooming makes larger.
  const [shrunk, setShrunk] = useState<number>();
  const box = useRef<HTMLDivElement>(null);
  const toggleZoom = (x = 0.5, y = 0.5) => {
    if (zoomed) setZoom(undefined);
    else if (image && shrunk === image.id) setZoom({ id: image.id, x, y });
  };
  /** Where a point falls on the picture, as fractions of it. */
  const onPicture = (clientX: number, clientY: number): [number, number] => {
    const img = box.current?.querySelector('img');
    if (!img) return [0.5, 0.5];
    const r = img.getBoundingClientRect();
    const clamp = (v: number) => Math.min(1, Math.max(0, v));
    return [clamp((clientX - r.left) / r.width), clamp((clientY - r.top) / r.height)];
  };
  // Centred on the point once the picture as it is has its size.
  const centre = () => {
    const el = box.current;
    const img = el?.querySelector('img');
    if (!zoomed || !el || !img || !img.naturalWidth) return;
    el.scrollLeft = zoom.x * img.naturalWidth - el.clientWidth / 2;
    el.scrollTop = zoom.y * img.naturalHeight - el.clientHeight / 2;
  };
  useLayoutEffect(centre, [zoomed, zoom]);
  // Dragged with the mouse while zoomed, as a hand moves a print.
  const drag = useRef<{ x: number; y: number; left: number; top: number }>(undefined);

  // The next picture loads while this one is looked at.
  const after = images.length > 1 ? at(1) : undefined;
  const next = after && `${href(after)}?view=screen`;
  useEffect(() => {
    if (next) new Image().src = next;
  }, [next]);

  return (
    <Dialog open={current !== undefined} onOpenChange={(open) => !open && close()}>
      <DialogContent
        className="gap-3 p-3 sm:max-w-[min(1200px,calc(100%-2rem))] sm:p-4"
        // The picture, not 上一張: Space or Enter must not go back a picture.
        initialFocus={() => box.current ?? true}
        onKeyDown={(e) => {
          if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
          const step = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0;
          const rise = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0;
          // Zoomed, the arrows move about the picture.
          if (zoomed && box.current && (step || rise)) {
            e.preventDefault();
            box.current.scrollLeft += step * 80;
            box.current.scrollTop += rise * 80;
          } else if (step) go(step);
        }}
      >
        {image && (
          <>
            <DialogTitle className="min-w-0 pr-10 text-[15px] font-medium wrap-anywhere">
              <FilePath name={image.name} />
            </DialogTitle>
            <div
              ref={box}
              tabIndex={-1}
              className={cn(
                'outline-none',
                'max-h-[calc(100dvh-10rem)] min-h-0 rounded-md',
                // A sideways swipe turns the page; two fingers zoom the page, as anywhere on a phone.
                zoomed
                  ? 'cursor-grab touch-manipulation overflow-auto overscroll-contain active:cursor-grabbing'
                  : 'touch-pan-y touch-pinch-zoom',
              )}
              onPointerDown={(e) => {
                lastPointer.current = e.pointerType;
                if (e.pointerType === 'touch') {
                  fingers.current.add(e.pointerId);
                  touch.current =
                    fingers.current.size === 1
                      ? { id: e.pointerId, x: e.clientX, y: e.clientY, at: e.timeStamp }
                      : undefined;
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
              onPointerCancel={(e) => {
                fingers.current.delete(e.pointerId);
                drag.current = undefined;
                touch.current = undefined;
              }}
              onPointerUp={(e) => {
                fingers.current.delete(e.pointerId);
                drag.current = undefined;
                const from = touch.current;
                if (!from || from.id !== e.pointerId) return;
                touch.current = undefined;
                const dx = e.clientX - from.x;
                const dy = e.clientY - from.y;
                if (!zoomed && Math.abs(dx) > 50 && Math.abs(dx) > 1.5 * Math.abs(dy)) {
                  go(dx < 0 ? 1 : -1);
                  return;
                }
                if (Math.hypot(dx, dy) > 10) return;
                const tap = { x: e.clientX, y: e.clientY, at: e.timeStamp };
                const last = lastTap.current;
                lastTap.current = tap;
                if (last && tap.at - last.at < 350 && Math.hypot(tap.x - last.x, tap.y - last.y) < 40) {
                  lastTap.current = undefined;
                  toggleZoom(...onPicture(tap.x, tap.y));
                }
              }}
              onDoubleClick={(e) => {
                // A double tap is told by its taps, as not every phone sends this.
                // On the box: while it is dragged, the box has the pointer.
                if (lastPointer.current === 'touch') return;
                toggleZoom(...onPicture(e.clientX, e.clientY));
              }}
            >
              <img
                key={image.id}
                // Scaled for a screen, which a phone can hold; zoomed, as it is.
                src={`${href(image)}?view=${zoomed ? 'page' : 'screen'}`}
                alt={image.name}
                draggable={false}
                onLoad={(e) => {
                  if (zoomed) return centre();
                  const img = e.currentTarget;
                  if (img.naturalWidth > img.clientWidth + 1 || img.naturalHeight > img.clientHeight + 1)
                    setShrunk(image.id);
                }}
                className={cn(
                  'select-none',
                  zoomed
                    ? 'mx-auto max-w-none'
                    : 'mx-auto max-h-[calc(100dvh-10rem)] w-auto max-w-full touch-pan-y touch-pinch-zoom rounded-md object-contain',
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
                  aria-label={zoomed ? m.resource_image_fit() : m.resource_image_actual_size()}
                >
                  {zoomed ? <ZoomOut /> : <ZoomIn />}
                </Button>
              )}
              {canDownload && (
                <a href={href(image)} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                  <Download />
                  {m.resource_download()}
                </a>
              )}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
