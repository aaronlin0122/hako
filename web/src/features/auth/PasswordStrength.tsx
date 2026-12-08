import { cn } from '@/lib/cn';
import { charCount } from '@/lib/text';
import { MIN_PASSWORD } from './schemas';

/** Four bars and a sentence about the password's length. */
export function PasswordStrength({ password }: { password: string }) {
  const n = charCount(password);
  if (n === 0) return <span className="text-[12.5px] text-fg-subtle">至少 {MIN_PASSWORD} 個字。</span>;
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
        {level === 1 ? `還差 ${MIN_PASSWORD - n} 個字（至少 ${MIN_PASSWORD} 個字）。` : `${n} 個字，夠安全。`}
      </span>
    </span>
  );
}
