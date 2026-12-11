import { useId, type ComponentProps, type ReactNode } from 'react';
import { Field, FieldDescription, FieldError, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/cn';

type TextFieldProps = Omit<ComponentProps<'input'>, 'onChange'> & {
  label: string;
  /** Keeps the label for screen readers only, when a heading already says it. */
  hideLabel?: boolean;
  hint?: ReactNode;
  error?: string | undefined;
  mono?: boolean;
  onValueChange: (value: string) => void;
};

/** A labelled text input with an optional hint and error, from shadcn's Field and Input. */
export function TextField({ label, hideLabel, hint, error, mono, className, onValueChange, ...input }: TextFieldProps) {
  const id = useId();
  const describedBy = `${id}-desc`;
  return (
    <Field data-invalid={error ? true : undefined} className={className}>
      <FieldLabel htmlFor={id} className={cn(hideLabel && 'sr-only')}>
        {label}
      </FieldLabel>
      <Input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={error || hint ? describedBy : undefined}
        className={cn(mono && 'font-mono md:text-[13px]')}
        onChange={(e) => onValueChange(e.target.value)}
        {...input}
      />
      {error ? (
        <FieldError id={describedBy}>{error}</FieldError>
      ) : (
        hint && <FieldDescription id={describedBy}>{hint}</FieldDescription>
      )}
    </Field>
  );
}
