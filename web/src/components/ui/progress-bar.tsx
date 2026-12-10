import { cn } from '@/lib/cn';

/** A thin bar showing how far something has got (0–1). */
export function ProgressBar({ value, className }: { value: number; className?: string }) {
  return (
    <div
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(value * 100)}
      className={cn('h-[3px] rounded-sm bg-line', className)}
    >
      <div className="h-[3px] rounded-sm bg-accent" style={{ width: `${value * 100}%` }} />
    </div>
  );
}
