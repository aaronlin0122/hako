import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group';
import { cn } from '@/lib/cn';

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
  const key = (v: T) => String(v ?? '');
  return (
    <ToggleGroup
      aria-label={label}
      value={[key(value)]}
      onValueChange={(next) => {
        const picked = options.find((o) => next.includes(key(o.value)) && o.value !== value);
        if (picked) onChange(picked.value);
      }}
      className={className}
    >
      {options.map((o) => {
        const on = o.value === value;
        return (
          <ToggleGroupItem key={key(o.value)} value={key(o.value)}>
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
