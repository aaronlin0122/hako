import { cn } from '@/lib/cn';

type PillsProps<T extends string | number> = {
  label: string;
  /** count, when given, follows the label in a lighter face. */
  options: readonly { value: T; label: string; count?: number }[];
  value: T;
  onChange: (value: T) => void;
};

/** The look of one rounded choice: filled when on. */
export function chip(on: boolean): string {
  return cn(
    'flex h-9 shrink-0 cursor-pointer items-center gap-1.5 rounded-full border px-4 transition-colors outline-none focus-visible:ring-2 focus-visible:ring-primary/50',
    on
      ? 'border-foreground bg-foreground font-semibold text-background'
      : 'border-border bg-card text-muted-foreground hover:text-foreground',
  );
}

/** A row of rounded buttons where exactly one is selected. */
export function Pills<T extends string | number>({ label, options, value, onChange }: PillsProps<T>) {
  return (
    <div role="radiogroup" aria-label={label} className="flex flex-wrap gap-2">
      {options.map((o) => {
        const on = o.value === value;
        return (
          <button
            key={String(o.value)}
            type="button"
            role="radio"
            aria-checked={on}
            onClick={() => onChange(o.value)}
            className={chip(on)}
          >
            {o.label}
            {o.count !== undefined && (
              <span className={cn('text-[12px] tabular-nums', on ? 'opacity-70' : 'text-subtle-foreground')}>
                {o.count}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}
