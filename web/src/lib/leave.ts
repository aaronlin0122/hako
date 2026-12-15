import { useRouter, type AnyRouter, type ToOptions } from '@tanstack/react-router';
import type { MouseEvent } from 'react';

// The page at each step of this tab's history, as far as this visit saw it.
const pages = new Map<number, string>();

/** Notes the page at each step of the history, for useLeave. */
export function rememberPages(router: AnyRouter) {
  router.subscribe('onResolved', ({ toLocation }) => {
    pages.set(router.history.location.state.__TSR_index, toLocation.pathname);
  });
}

const section = (pathname: string) => pathname.split('/')[1];

/**
 * A link's click that leaves a full-screen page (the reader, the player) for
 * the page it was opened from: back to that step when only steps of this
 * page (other episodes, filling the window) came after it, so the page is
 * where it was scrolled to and the history gains no step; otherwise in place
 * of this one. Clicks that open a new tab or window are left to the link.
 */
export function useLeave(to: ToOptions) {
  const router = useRouter();
  const leave = () => {
    const { pathname } = router.buildLocation(to);
    const here = router.history.location.state.__TSR_index;
    const own = section(router.history.location.pathname);
    for (let i = here - 1; i >= 0; i--) {
      const page = pages.get(i);
      if (page === pathname) return router.history.go(i - here);
      if (page === undefined || section(page) !== own) break;
    }
    void router.navigate({ ...to, replace: true });
  };
  const onClick = (e: MouseEvent) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    leave();
  };
  return { leave, onClick };
}
