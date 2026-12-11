import type { ComponentProps } from 'react';
import { cn } from '@/lib/cn';

/* shadcn/ui's Label (base-nova). Wrapping a checkbox, it dims with it. */
function Label({ className, ...props }: ComponentProps<'label'>) {
  return (
    <label
      data-slot="label"
      className={cn(
        'flex items-center gap-2 leading-none font-medium select-none group-data-[disabled=true]:pointer-events-none group-data-[disabled=true]:opacity-50 has-data-disabled:cursor-not-allowed has-data-disabled:text-muted-foreground peer-disabled:cursor-not-allowed peer-disabled:opacity-50',
        className,
      )}
      {...props}
    />
  );
}

export { Label };
