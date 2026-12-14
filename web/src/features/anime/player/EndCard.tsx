import type { ReactNode } from 'react';

type EndCardProps = {
  eyebrow?: ReactNode;
  title?: ReactNode;
  note?: ReactNode;
  /** The buttons, in a row. */
  children: ReactNode;
};

/** What comes after an episode, over its last frame and clear of the controls under it. */
export function EndCard({ eyebrow, title, note, children }: EndCardProps) {
  return (
    // data-interactive: a tap on it is not a tap on the video, which would
    // play the episode again from its start.
    <div
      data-interactive
      className="absolute inset-0 flex flex-col items-center justify-center gap-1.5 bg-scrim/80 px-6 pt-4 pb-20 text-center text-player-fg sm:gap-2 sm:pb-24"
    >
      {eyebrow && <p className="text-[13px] text-player-muted sm:text-[14px]">{eyebrow}</p>}
      {title && <p className="line-clamp-1 text-base font-semibold sm:line-clamp-2 sm:text-lg">{title}</p>}
      {note && <p className="text-[13px] opacity-80 sm:text-[14px]">{note}</p>}
      <div className="mt-2 flex flex-wrap justify-center gap-3 sm:mt-4">{children}</div>
    </div>
  );
}

const compact = 'max-sm:h-9 max-sm:px-3.5 max-sm:text-[13px]';
/** The way on, filled. */
export const endCardPrimary = `bg-player-accent text-player-bg hover:bg-player-accent/90 ${compact}`;
/** The other choice, outlined. */
export const endCardSecondary = `border-on-scrim/30 bg-transparent text-player-fg hover:bg-on-scrim/10 hover:text-player-fg ${compact}`;
