import { useId, type InputHTMLAttributes, type ReactNode } from 'react';
import { cn } from '@/lib/cn';

type FieldProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'onChange'> & {
  label: string;
  /** Keeps the label for screen readers only, when a heading already says it. */
  hideLabel?: boolean;
  hint?: ReactNode;
  error?: string | undefined;
  mono?: boolean;
  onValueChange: (value: string) => void;
};

/** A labelled text input with an optional hint and error message. */
export function Field({ label, hideLabel, hint, error, mono, className, onValueChange, ...input }: FieldProps) {
  const id = useId();
  const describedBy = `${id}-desc`;
  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <label htmlFor={id} className={hideLabel ? 'sr-only' : 'font-medium'}>
        {label}
      </label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={error || hint ? describedBy : undefined}
        className={cn(
          'h-11 rounded-xl border border-border bg-card px-3 text-foreground outline-none placeholder:text-faint-foreground focus:border-primary',
          error && 'border-primary',
          mono && 'font-mono text-[13px]',
        )}
        onChange={(e) => onValueChange(e.target.value)}
        {...input}
      />
      {(error || hint) && (
        <span id={describedBy} className={cn('text-[12.5px]', error ? 'text-primary' : 'text-subtle-foreground')}>
          {error ?? hint}
        </span>
      )}
    </div>
  );
}
