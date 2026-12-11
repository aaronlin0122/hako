import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from 'react';
import { m } from '@/paraglide/messages';
import { useDismiss } from './use-dismiss';

const width = 280;
const margin = 8;

/**
 * A small ⓘ beside a line, holding the details most people can skip. A
 * mouse shows it on hover; a tap or a key press opens and closes it, since
 * a phone has no hover. Placed below the icon, kept inside the screen,
 * and closed when the page scrolls.
 */
export function InfoTip({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const [style, setStyle] = useState<CSSProperties>();
  const root = useRef<HTMLSpanElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  const close = useCallback(() => {
    setOpen(false);
    setStyle(undefined);
  }, []);
  useDismiss(root, open, close);

  // Fixed in place, so it would part from the icon as the page scrolls.
  useEffect(() => {
    if (!open) return;
    addEventListener('scroll', close, { capture: true, passive: true });
    return () => removeEventListener('scroll', close, { capture: true });
  }, [open, close]);

  useLayoutEffect(() => {
    if (!open || !button.current) return;
    const r = button.current.getBoundingClientRect();
    const w = Math.min(width, innerWidth - 2 * margin);
    const left = Math.min(Math.max(r.left + r.width / 2 - w / 2, margin), innerWidth - w - margin);
    setStyle({ top: r.bottom + 6, left, width: w });
  }, [open]);

  return (
    <span
      ref={root}
      className="inline-flex align-[-0.2em]"
      onPointerEnter={(e) => e.pointerType === 'mouse' && setOpen(true)}
      onPointerLeave={(e) => e.pointerType === 'mouse' && close()}
    >
      <button
        ref={button}
        type="button"
        aria-label={m.common_more_info()}
        aria-expanded={open}
        aria-describedby={open ? id : undefined}
        onClick={() => (open ? close() : setOpen(true))}
        className="ml-1 grid size-5 cursor-pointer place-items-center rounded-full text-subtle-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-primary/50"
      >
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden>
          <circle cx="12" cy="12" r="9" />
          <path d="M12 11v5M12 8h.01" strokeLinecap="round" />
        </svg>
      </button>
      {open && (
        <span
          id={id}
          role="tooltip"
          style={style ?? { visibility: 'hidden' }}
          className="fixed z-50 rounded-md border border-border bg-card p-3 text-left text-[13px] leading-relaxed font-normal text-foreground shadow-lift"
        >
          {children}
        </span>
      )}
    </span>
  );
}
