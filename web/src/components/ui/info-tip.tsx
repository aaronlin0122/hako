import { Info } from 'lucide-react';
import type { ReactNode } from 'react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { m } from '@/paraglide/messages';

/**
 * A small ⓘ beside a line, holding the details most people can skip: a
 * shadcn Popover that a mouse opens on hover and a tap opens and closes,
 * since a phone has no hover.
 */
export function InfoTip({ children }: { children: ReactNode }) {
  return (
    <Popover>
      <PopoverTrigger
        openOnHover
        delay={100}
        aria-label={m.common_more_info()}
        className="ml-1 inline-grid size-5 cursor-pointer pointer-coarse:-m-[13px] pointer-coarse:ml-0 pointer-coarse:size-tap place-items-center rounded-full align-[-0.25em] text-subtle-foreground outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 data-popup-open:text-foreground"
      >
        <Info size={15} strokeWidth={2} />
      </PopoverTrigger>
      <PopoverContent className="text-[13px] leading-relaxed font-normal">{children}</PopoverContent>
    </Popover>
  );
}
