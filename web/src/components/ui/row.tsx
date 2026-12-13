import { ChevronLeft, ChevronRight } from 'lucide-react';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { cn } from 'cn';
import { Button } from '@/components/ui/button';
import { m } from '@/paraglide/messages';

type RowProps = {
  title: string;
  /** Beside the title, such as a link to everything the row samples. */
  action?: ReactNode;
  /** The gap between the row's items. */
  className: string;
  children: ReactNode;
};

/**
 * A titled row that scrolls sideways. Where it does not all fit, buttons beside
 * the title page through it on wider screens, for a mouse without a wheel
 * that scrolls sideways; on phones a swipe does.
 */
export function Row({ title, action, className, children }: RowProps) {
  const ref = useRef<HTMLDivElement>(null);
  const [ends, setEnds] = useState({ start: true, end: true });
  const measure = useCallback(() => {
    const el = ref.current;
    if (!el) return;
    const start = el.scrollLeft <= 1;
    const end = el.scrollLeft + el.clientWidth >= el.scrollWidth - 1;
    setEnds((was) => (was.start === start && was.end === end ? was : { start, end }));
  }, []);
  // Items come and go without the row's own box changing size.
  useEffect(measure);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  }, [measure]);
  const page = (direction: 1 | -1) => {
    const el = ref.current;
    el?.scrollBy({ left: direction * el.clientWidth * 0.9, behavior: 'smooth' });
  };
  return (
    <section className="flex flex-col gap-4">
      <div className="flex items-center gap-2">
        <h2 className="flex-1 text-lg font-semibold">{title}</h2>
        {action}
        {!(ends.start && ends.end) && (
          <div className="flex gap-1 max-md:hidden">
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={m.common_row_back()}
              disabled={ends.start}
              onClick={() => page(-1)}
            >
              <ChevronLeft />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={m.common_row_forward()}
              disabled={ends.end}
              onClick={() => page(1)}
            >
              <ChevronRight />
            </Button>
          </div>
        )}
      </div>
      {/* On phones the row runs to the screen's edges, and snaps within the page's margin. */}
      <div
        ref={ref}
        onScroll={measure}
        className={cn(
          '-mx-5 flex snap-x overflow-x-auto scroll-px-5 px-5 pb-2 [scrollbar-width:none] md:mx-0 md:scroll-px-0 md:px-0',
          className,
        )}
      >
        {children}
      </div>
    </section>
  );
}
