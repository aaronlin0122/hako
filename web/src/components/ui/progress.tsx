import { Progress as ProgressPrimitive } from '@base-ui/react/progress';
import { cn } from '@/lib/cn';

/* shadcn/ui's Progress (Base UI, base-nova), hako's thin line. Value is 0–100. */
function Progress({ className, value, ...props }: ProgressPrimitive.Root.Props) {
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
          className="h-full rounded-full bg-primary transition-all"
        />
      </ProgressPrimitive.Track>
    </ProgressPrimitive.Root>
  );
}

export { Progress };
