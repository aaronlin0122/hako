import { cn } from '@/lib/cn';

type PillsProps<T extends string | number> = {
  label: string;
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
};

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
            className={cn(
              'h-9 cursor-pointer rounded-full border px-4 outline-none focus-visible:ring-2 focus-visible:ring-accent/50',
              on ? 'border-primary bg-primary text-on-primary' : 'border-line bg-bg text-fg hover:bg-hover',
            )}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}
