import { Button as ButtonPrimitive } from '@base-ui/react/button';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from 'cn';

/*
 * shadcn/ui's Button (Base UI, base-nova), with hako's shape: round ends,
 * 40px tall by default so a thumb finds it.
 */
const buttonClasses = cva(
  "group/button inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-full border border-transparent bg-clip-padding font-medium whitespace-nowrap transition-all outline-none select-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 active:not-aria-[haspopup]:translate-y-px disabled:pointer-events-none disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground shadow-card hover:bg-primary/90',
        outline:
          'border-border bg-card text-foreground hover:bg-accent aria-expanded:bg-accent aria-expanded:text-accent-foreground',
        secondary: 'bg-secondary text-secondary-foreground hover:bg-accent',
        ghost:
          'text-muted-foreground hover:bg-accent hover:text-accent-foreground aria-expanded:bg-accent aria-expanded:text-accent-foreground',
        destructive: 'text-destructive hover:bg-destructive-muted focus-visible:ring-destructive/20',
        link: 'text-primary underline-offset-4 hover:underline',
      },
      size: {
        default: 'h-10 px-5 pointer-coarse:min-h-tap',
        sm: 'h-8 px-3 text-[13px] pointer-coarse:min-h-tap pointer-coarse:px-4 pointer-coarse:text-[14px]',
        icon: 'size-10 pointer-coarse:min-h-tap pointer-coarse:min-w-tap',
        'icon-sm': 'size-8 pointer-coarse:min-h-tap pointer-coarse:min-w-tap',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
);

/** A button's classes, merged so a variant's border or fill wins over the base's, for links drawn as buttons. */
function buttonVariants(...args: Parameters<typeof buttonClasses>) {
  return cn(buttonClasses(...args));
}

function Button({
  className,
  variant = 'default',
  size = 'default',
  ...props
}: ButtonPrimitive.Props & VariantProps<typeof buttonClasses>) {
  return <ButtonPrimitive data-slot="button" className={cn(buttonClasses({ variant, size, className }))} {...props} />;
}

export { Button, buttonVariants };
