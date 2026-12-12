import { cn } from 'cn';
import { charCount } from '@/lib/text';
import { MIN_PASSWORD } from './schemas';
import { m } from '@/paraglide/messages';

/** Four bars and a sentence about the password's length. */
export function PasswordStrength({ password }: { password: string }) {
  const n = charCount(password);
  if (n === 0)
    return <span className="text-[12.5px] text-subtle-foreground">{m.password_min({ min: MIN_PASSWORD })}</span>;
  const level = n < MIN_PASSWORD ? 1 : n < 16 ? 3 : 4;
  const color = level === 1 ? 'bg-destructive' : 'bg-success';
  return (
    <span className="flex flex-col gap-1.5">
      <span className="flex gap-1" aria-hidden>
        {[1, 2, 3, 4].map((i) => (
          <span key={i} className={cn('h-[3px] flex-1 rounded-full', i <= level ? color : 'bg-border')} />
        ))}
      </span>
      <span className={cn('text-[12.5px]', level === 1 ? 'text-destructive' : 'text-subtle-foreground')}>
        {level === 1 ? m.password_short({ missing: MIN_PASSWORD - n, min: MIN_PASSWORD }) : m.password_ok({ count: n })}
      </span>
    </span>
  );
}
