import { cn } from '@/lib/cn';

/** The hako mark and name. */
export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn('flex items-center gap-2 text-lg font-bold tracking-tight', className)}>
      <span aria-hidden className="grid size-7 place-items-center rounded-lg bg-primary text-primary-foreground">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
          <path d="M4 7.5 12 3l8 4.5v9L12 21l-8-4.5z" />
        </svg>
      </span>
      hako
    </span>
  );
}
