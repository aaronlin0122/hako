import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { cn } from 'cn';
import { tidyLines } from '@/lib/text';
import { m } from '@/paraglide/messages';

type SummaryProps = {
  text: string;
  /** Lines shown until asked for more. */
  lines?: 3 | 4;
  className?: string;
};

/** A work's or an episode's summary, folded to a few lines until asked for. */
export function Summary({ text: raw, lines = 4, className }: SummaryProps) {
  const [open, setOpen] = useState(false);
  const text = tidyLines(raw);
  const long = text.length > (lines === 3 ? 120 : 180);
  return (
    <div className="flex max-w-[760px] flex-col items-start gap-1.5">
      <p
        className={cn(
          'text-[15px] leading-[1.85] whitespace-pre-line text-muted-foreground',
          long && !open && (lines === 3 ? 'line-clamp-3' : 'line-clamp-4'),
          className,
        )}
      >
        {text}
      </p>
      {long && (
        <Button
          variant="link"
          onClick={() => setOpen((o) => !o)}
          className="h-auto self-start p-0 text-[13px] text-subtle-foreground hover:text-foreground"
        >
          {open ? m.common_show_less() : m.common_show_more()}
        </Button>
      )}
    </div>
  );
}
