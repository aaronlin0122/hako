import { Link, type LinkProps } from '@tanstack/react-router';
import { cn } from 'cn';
import { ChevronLeft } from 'lucide-react';

/** 「‹ place」 at the top of a page, leading up to where it sits; a finger's height on touch screens. */
function BackLink({ className, children, ...link }: LinkProps & { className?: string; children: string }) {
  return (
    <Link
      {...link}
      className={cn(
        '-ml-1.5 flex min-h-8 items-center gap-0.5 self-start rounded-md pr-2 text-muted-foreground hover:text-foreground pointer-coarse:-my-[8px] pointer-coarse:min-h-tap',
        className,
      )}
    >
      <ChevronLeft size={20} aria-hidden />
      {children}
    </Link>
  );
}

export { BackLink };
