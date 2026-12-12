import { Progress as ProgressPrimitive } from '@base-ui/react/progress';
import { cn } from 'cn';

/* shadcn/ui's Progress (Base UI, base-nova), hako's thin line. Value is 0–100.
   variant="scrim" is for a bar on a picture or a scrim: the light theme's primary
   is near black and vanishes there, so the filled part is on-scrim instead. */
function Progress({
  className,
  value,
  variant = 'default',
  ...props
}: ProgressPrimitive.Root.Props & { variant?: 'default' | 'scrim' }) {
  return (
    <ProgressPrimitive.Root
      value={value}
      data-slot="progress"
      className={cn('flex h-[3px] w-full overflow-hidden rounded-full bg-border', className)}
      {...props}
    >
      <ProgressPrimitive.Track data-slot="progress-track" className="relative flex h-full w-full items-center">
        <ProgressPrimitive.Indicator
          data-slot="progress-indicator"
          className={cn('h-full rounded-full transition-all', variant === 'scrim' ? 'bg-on-scrim' : 'bg-primary')}
        />
      </ProgressPrimitive.Track>
    </ProgressPrimitive.Root>
  );
}

export { Progress };
