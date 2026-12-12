import { Eye, EyeOff } from 'lucide-react';
import { useId, useState, type ComponentProps, type KeyboardEvent, type ReactNode } from 'react';
import { Button } from '@/components/ui/button';
import { Field, FieldDescription, FieldError, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { m } from '@/paraglide/messages';
import { cn } from 'cn';

type TextFieldProps = Omit<ComponentProps<'input'>, 'onChange'> & {
  label: string;
  /** Keeps the label for screen readers only, when a heading already says it. */
  hideLabel?: boolean;
  hint?: ReactNode;
  error?: string | undefined;
  mono?: boolean;
  onValueChange: (value: string) => void;
};

/**
 * A labelled text input with an optional hint and error, from shadcn's Field
 * and Input. A password field has a button that shows what was typed, and
 * says when Caps Lock is on.
 */
export function TextField({
  label,
  hideLabel,
  hint,
  error,
  mono,
  className,
  onValueChange,
  onKeyDown,
  onKeyUp,
  ...input
}: TextFieldProps) {
  const id = useId();
  const describedBy = `${id}-desc`;
  const [shown, setShown] = useState(false);
  const [caps, setCaps] = useState(false);
  const secret = input.type === 'password';
  // A password cleared (as after it was saved) is hidden again.
  const [wasEmpty, setWasEmpty] = useState(!input.value);
  if (!input.value !== wasEmpty) {
    setWasEmpty(!input.value);
    if (!input.value) setShown(false);
  }
  const watchCaps = (e: KeyboardEvent<HTMLInputElement>) => {
    if (secret) setCaps(e.getModifierState('CapsLock'));
  };
  return (
    <Field data-invalid={error ? true : undefined} className={className}>
      <FieldLabel htmlFor={id} className={cn(hideLabel && 'sr-only')}>
        {label}
      </FieldLabel>
      <div className="relative">
        <Input
          id={id}
          aria-invalid={error ? true : undefined}
          aria-describedby={error || hint ? describedBy : undefined}
          className={cn(mono && 'font-mono md:text-[13px]', secret && 'pr-12 pointer-coarse:pr-14')}
          onChange={(e) => onValueChange(e.target.value)}
          {...input}
          onKeyDown={(e) => {
            watchCaps(e);
            onKeyDown?.(e);
          }}
          onKeyUp={(e) => {
            watchCaps(e);
            onKeyUp?.(e);
          }}
          type={secret && shown ? 'text' : input.type}
        />
        {secret && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={m.common_show_password()}
            aria-pressed={shown}
            disabled={input.disabled}
            onClick={() => setShown((s) => !s)}
            className="absolute inset-y-0 right-1.5 my-auto"
          >
            {shown ? <EyeOff /> : <Eye />}
          </Button>
        )}
      </div>
      {caps && (
        <FieldDescription role="status" className="text-foreground">
          {m.common_caps_lock()}
        </FieldDescription>
      )}
      {error ? (
        <FieldError id={describedBy}>{error}</FieldError>
      ) : (
        hint && <FieldDescription id={describedBy}>{hint}</FieldDescription>
      )}
    </Field>
  );
}
