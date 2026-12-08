import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

type CheckboxProps = {
  checked: boolean;
  onCheckedChange?: (checked: boolean) => void;
  disabled?: boolean;
  children: ReactNode;
};

export function Checkbox({ checked, onCheckedChange, disabled, children }: CheckboxProps) {
  return (
    <label className={cn('flex cursor-pointer items-center gap-2.5', disabled && 'cursor-default text-fg-muted')}>
      <input
        type="checkbox"
        className="peer sr-only"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onCheckedChange?.(e.target.checked)}
      />
      <span
        aria-hidden
        className={cn(
          'grid size-4 place-items-center rounded border text-[11px] peer-focus-visible:ring-2 peer-focus-visible:ring-accent/50',
          checked ? 'border-primary bg-primary text-on-primary' : 'border-fg-faint',
        )}
      >
        {checked ? '✓' : ''}
      </span>
      {children}
    </label>
  );
}
