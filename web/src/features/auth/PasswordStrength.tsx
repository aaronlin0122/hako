import { cn } from '@/lib/cn';
import { charCount } from '@/lib/text';
import { MIN_PASSWORD } from './schemas';
import { m } from '@/paraglide/messages';

/** Four bars and a sentence about the password's length. */
export function PasswordStrength({ password }: { password: string }) {
  const n = charCount(password);
  if (n === 0) return <span className="text-[12.5px] text-fg-subtle">{m.password_min({ min: MIN_PASSWORD })}</span>;
  const level = n < MIN_PASSWORD ? 1 : n < 16 ? 3 : 4;
  const color = level === 1 ? 'bg-accent' : 'bg-ok';
  return (
    <span className="flex flex-col gap-1.5">
      <span className="flex gap-1" aria-hidden>
        {[1, 2, 3, 4].map((i) => (
          <span key={i} className={cn('h-[3px] flex-1 rounded-full', i <= level ? color : 'bg-line')} />
        ))}
      </span>
      <span className={cn('text-[12.5px]', level === 1 ? 'text-accent' : 'text-fg-subtle')}>
        {level === 1 ? m.password_short({ missing: MIN_PASSWORD - n, min: MIN_PASSWORD }) : m.password_ok({ count: n })}
      </span>
    </span>
  );
}
