import type { ComponentProps } from 'react';
import { cn } from '@/lib/cn';

/* shadcn/ui's Textarea (base-nova), matching hako's Input. */
function Textarea({ className, ...props }: ComponentProps<'textarea'>) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        'flex field-sizing-content min-h-16 w-full rounded-xl border border-input bg-card px-3 py-2.5 text-base text-foreground transition-colors outline-none placeholder:text-faint-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/30 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 md:text-[14px]',
        className,
      )}
      {...props}
    />
  );
}

export { Textarea };
