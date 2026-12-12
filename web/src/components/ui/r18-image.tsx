import { cn } from 'cn';
import { useEffect, useRef, useState, type ComponentProps } from 'react';

type Shown = 'no' | 'pointed' | 'tapped';

/**
 * A picture that, with blur, stays blurred until it is pointed at; on a
 * touch screen the first tap on it shows it instead of following the link
 * or pressing the button it is in.
 */
export function R18Image({ blur, className, ...props }: ComponentProps<'img'> & { blur: boolean }) {
  const ref = useRef<HTMLImageElement>(null);
  const [shown, setShown] = useState<Shown>('no');
  useEffect(() => {
    const img = ref.current;
    // Covers sit under titles and shades: listen on what holds them.
    const target = img?.closest<HTMLElement>('a, button') ?? img?.parentElement;
    if (!blur || !target) return;
    let mouse = true;
    let now: Shown = 'no';
    const show = (next: Shown) => {
      now = next;
      setShown(next);
    };
    const down = (e: PointerEvent) => {
      mouse = e.pointerType === 'mouse';
    };
    const enter = (e: PointerEvent) => {
      if (e.pointerType === 'mouse' && now === 'no') show('pointed');
    };
    const leave = (e: PointerEvent) => {
      if (e.pointerType === 'mouse' && now === 'pointed') show('no');
    };
    const click = (e: Event) => {
      if (mouse || now === 'tapped') return;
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
  }, [blur]);
  return (
    <img
      ref={ref}
      {...props}
      className={cn(className, blur && 'transition-[filter] duration-300', blur && shown === 'no' && 'blur-xl')}
    />
  );
}
