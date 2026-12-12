import { useLocation } from '@tanstack/react-router';
import { useCallback, useState } from 'react';

/** How many more items each batch shows. */
const BATCH = 60;

// How far each list had been shown, by history entry, so that going back to
// it (where the router puts the scroll back) finds the items it left, while
// opening it afresh starts from the first batch.
const shownBefore = new Map<string, number>();
const KEPT = 30;

/**
 * Shows a long list a batch at a time: the next batch comes as the end of
 * the shown ones nears. A new list (another filter or order) starts again
 * from the first batch.
 */
export function useBatches(list: string) {
  const entry = useLocation({ select: (l) => l.state.__TSR_key });
  const key = `${entry ?? ''}|${list}`;
  const [state, setState] = useState(() => ({ key, shown: shownBefore.get(key) ?? BATCH }));
  let shown = state.shown;
  if (state.key !== key) {
    shown = shownBefore.get(key) ?? BATCH;
    setState({ key, shown });
  }
  const more = useCallback(() => {
    setState((s) => {
      const next = { key: s.key, shown: s.shown + BATCH };
      shownBefore.delete(s.key);
      shownBefore.set(s.key, next.shown);
      for (const old of shownBefore.keys()) {
        if (shownBefore.size <= KEPT) break;
        shownBefore.delete(old);
      }
      return next;
    });
  }, []);
  return { shown, more };
}

/**
 * Put after the shown items: asks for more once it comes within a couple of
 * screens of view. Keyed by how many are shown, it is a new element after each
 * batch, so it asks again if it is still in reach.
 */
export function MoreTrigger({ onReach }: { onReach: () => void }) {
  const ref = useCallback(
    (el: HTMLElement | null) => {
      if (!el) return;
      const observer = new IntersectionObserver(
        (entries) => {
          if (entries.some((e) => e.isIntersecting)) onReach();
        },
        { rootMargin: '1500px 0px' },
      );
      observer.observe(el);
      return () => observer.disconnect();
    },
    [onReach],
  );
  return <div ref={ref} aria-hidden />;
}
