import { Toggle as TogglePrimitive } from '@base-ui/react/toggle';
import { ToggleGroup as ToggleGroupPrimitive } from '@base-ui/react/toggle-group';
import { toggleVariants } from '@/components/ui/toggle';
import { cn } from '@/lib/cn';

/* shadcn/ui's ToggleGroup (Base UI, base-nova), chips with a gap. */

function ToggleGroup({ className, ...props }: ToggleGroupPrimitive.Props) {
  return (
    <ToggleGroupPrimitive
      data-slot="toggle-group"
      className={cn('group/toggle-group flex flex-wrap items-center gap-2', className)}
      {...props}
    />
  );
}

function ToggleGroupItem({ className, ...props }: TogglePrimitive.Props) {
  return <TogglePrimitive data-slot="toggle-group-item" className={cn(toggleVariants(), className)} {...props} />;
}

export { ToggleGroup, ToggleGroupItem };
