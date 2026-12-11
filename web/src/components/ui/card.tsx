import { mergeProps } from '@base-ui/react/merge-props';
import { useRender } from '@base-ui/react/use-render';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';

/*
 * shadcn/ui's Card, in hako's shape: a rounded raised panel. Through Base
 * UI's render prop it can be a list or a link as well as a box; the list
 * variant splits its rows with hairlines, each row padding itself.
 */
const cardVariants = cva('rounded-2xl border border-border bg-card text-card-foreground', {
  variants: {
    variant: {
      default: '',
      list: 'flex flex-col divide-y divide-border-soft overflow-hidden',
    },
  },
  defaultVariants: { variant: 'default' },
});

function Card({
  className,
  variant,
  render,
  ...props
}: useRender.ComponentProps<'div'> & VariantProps<typeof cardVariants>) {
  return useRender({
    defaultTagName: 'div',
    props: mergeProps<'div'>({ className: cn(cardVariants({ variant }), className) }, props),
    render,
    state: { slot: 'card' },
  });
}

export { Card };
