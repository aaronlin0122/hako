import { m } from '@/paraglide/messages';

/**
 * The first stop for the Tab key: past the header and its links to the
 * page itself. Hidden until it has focus.
 */
export function SkipLink() {
  return (
    <a
      href="#main"
      onClick={(e) => {
        const main = document.getElementById('main');
        if (!main) return;
        e.preventDefault();
        main.tabIndex = -1;
        main.focus();
      }}
      className="sr-only rounded-full bg-primary text-[14px] font-medium text-primary-foreground shadow-lg focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:px-4 focus:py-2"
    >
      {m.nav_skip()}
    </a>
  );
}
