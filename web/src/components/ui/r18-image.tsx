import { cn } from 'cn';
import { useEffect, useRef, useState, type ComponentProps } from 'react';

type Shown = 'pointed' | 'tapped';

/**
 * A picture that, with blur, stays blurred until it is pointed at; on a
 * touch screen the first tap on it shows it instead of following the link
 * or pressing the button it is in. Another picture starts blurred again.
 */
export function R18Image({ blur, src, className, ...props }: ComponentProps<'img'> & { blur: boolean }) {
  const ref = useRef<HTMLImageElement>(null);
  // Which picture is shown, and how: a viewer that moves on shows the next blurred.
  const [shown, setShown] = useState<{ src: string | undefined; how: Shown }>();
  useEffect(() => {
    const img = ref.current;
    // Covers sit under titles and shades: listen on what holds them.
    const target = img?.closest<HTMLElement>('a, button') ?? img?.parentElement;
    if (!blur || !target) return;
    let mouse = true;
    let now: Shown | undefined;
    const show = (how: Shown | undefined) => {
      now = how;
      setShown(how && { src, how });
    };
    const down = (e: PointerEvent) => {
      mouse = e.pointerType === 'mouse';
    };
    const enter = (e: PointerEvent) => {
      if (e.pointerType === 'mouse' && !now) show('pointed');
    };
    const leave = (e: PointerEvent) => {
      if (e.pointerType === 'mouse' && now === 'pointed') show(undefined);
    };
    const click = (e: MouseEvent) => {
      // A key press clicks with no pointer: it follows the link.
      if (mouse || e.detail === 0 || now === 'tapped') return;
      e.preventDefault();
      e.stopPropagation();
      show('tapped');
    };
    target.addEventListener('pointerdown', down);
    target.addEventListener('pointerenter', enter);
    target.addEventListener('pointerleave', leave);
    target.addEventListener('click', click, { capture: true });
    return () => {
      target.removeEventListener('pointerdown', down);
      target.removeEventListener('pointerenter', enter);
      target.removeEventListener('pointerleave', leave);
      target.removeEventListener('click', click, { capture: true });
    };
  }, [blur, src]);
  const blurred = blur && shown?.src !== src;
  return (
    <img
      ref={ref}
      src={src}
      {...props}
      className={cn(className, blur && 'transition-[filter] duration-300', blurred && 'blur-xl')}
    />
  );
}
