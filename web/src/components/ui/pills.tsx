import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group';
import { cn } from 'cn';

type PillsProps<T extends string | number | undefined> = {
  label: string;
  /** count, when given, follows the label in a lighter face. */
  options: readonly { value: T; label: string; count?: number | undefined }[];
  value: T;
  onChange: (value: T) => void;
  className?: string;
};

/** A row of chips where exactly one is pressed, on shadcn's ToggleGroup. */
export function Pills<T extends string | number | undefined>({
  label,
  options,
  value,
  onChange,
  className,
}: PillsProps<T>) {
  // Chips are keyed by position: Base UI ignores an empty value, which an
  // undefined option ("all") would otherwise become.
  return (
    <ToggleGroup
      aria-label={label}
      value={[String(options.findIndex((o) => o.value === value))]}
      onValueChange={(next) => {
        const picked = options.find((o, i) => next.includes(String(i)) && o.value !== value);
        if (picked) onChange(picked.value);
      }}
      className={className}
    >
      {options.map((o, i) => {
        const on = o.value === value;
        return (
          <ToggleGroupItem key={String(i)} value={String(i)}>
            {o.label}
            {o.count !== undefined && (
              <span className={cn('text-[12px] tabular-nums', on ? 'opacity-70' : 'text-subtle-foreground')}>
                {o.count}
              </span>
            )}
          </ToggleGroupItem>
        );
      })}
    </ToggleGroup>
  );
}
