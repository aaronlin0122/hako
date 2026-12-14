import { useRouterState } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { m } from '@/paraglide/messages';

/** A wait shorter than this shows nothing: the bar would only flicker. */
const showAfter = 150;

/**
 * A thin bar across the top while the next page loads its data: the old
 * page stays until then, and on a slow phone connection a tap would look
 * like it did nothing.
 */
export function NavProgress() {
  const pending = useRouterState({ select: (s) => s.status === 'pending' });
  const [shown, setShown] = useState(false);
  useEffect(() => {
    if (!pending) return;
    const timer = setTimeout(() => setShown(true), showAfter);
    return () => {
      clearTimeout(timer);
      setShown(false);
    };
  }, [pending]);
  if (!shown) return null;
  return (
    <div
      role="progressbar"
      aria-label={m.common_loading()}
      className="pointer-events-none fixed inset-x-0 top-0 z-50 h-0.5 overflow-hidden bg-primary/15"
    >
      <div className="h-full w-1/3 animate-nav-progress bg-primary motion-reduce:animate-none" />
    </div>
  );
}
