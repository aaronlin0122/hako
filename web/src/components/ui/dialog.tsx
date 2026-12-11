import { useEffect, useRef, type ReactNode } from 'react';
import { m } from '@/paraglide/messages';

type DialogProps = {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
};

/** A modal built on the native <dialog> element (focus trap and Esc for free). */
export function Dialog({ open, onClose, title, children }: DialogProps) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (open && !el.open) el.showModal();
    if (!open && el.open) el.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && onClose()}
      className="m-auto w-[520px] max-w-[calc(100%-32px)] rounded-xl bg-bg p-0 text-fg shadow-2xl backdrop:bg-black/30"
    >
      <div className="flex flex-col gap-5 p-7">
        <div className="flex items-center">
          <h2 className="flex-1 text-xl font-semibold">{title}</h2>
          <button
            type="button"
            aria-label={m.common_close()}
            onClick={onClose}
            className="grid size-8 cursor-pointer place-items-center rounded-md text-lg text-fg-subtle hover:bg-hover"
          >
            ×
          </button>
        </div>
        {children}
      </div>
    </dialog>
  );
}
