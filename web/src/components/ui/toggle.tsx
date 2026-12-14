import { Toggle as TogglePrimitive } from '@base-ui/react/toggle';
import { cva } from 'class-variance-authority';

/*
 * shadcn/ui's toggle look (base-nova), as hako draws it: a rounded chip,
 * filled when pressed.
 */
const toggleVariants = cva(
  "inline-flex h-9 shrink-0 pointer-coarse:min-h-tap cursor-pointer items-center justify-center gap-1.5 rounded-full border border-border bg-card px-4 whitespace-nowrap text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 data-pressed:border-foreground data-pressed:bg-foreground data-pressed:font-semibold data-pressed:text-background [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
);

/** shadcn/ui's Toggle (Base UI), unstyled here: each use draws its own pressed state. */
function Toggle({ ...props }: TogglePrimitive.Props) {
  return <TogglePrimitive data-slot="toggle" {...props} />;
}

export { Toggle, toggleVariants };
