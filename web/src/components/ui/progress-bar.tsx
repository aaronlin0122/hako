import { cn } from '@/lib/cn';

type ProgressBarProps = {
  value: number;
  /** What it measures, for screen readers. */
  label: string;
  className?: string;
};

/** A thin bar showing how far something has got (0–1). */
export function ProgressBar({ value, label, className }: ProgressBarProps) {
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(value * 100)}
      className={cn('h-[3px] rounded-sm bg-border', className)}
    >
      <div className="h-[3px] rounded-sm bg-primary" style={{ width: `${value * 100}%` }} />
    </div>
  );
}
