import type { ReactNode } from 'react';
import { Logo } from '@/components/ui/logo';

/** The centred single column used by login, setup and invite pages. */
export function AuthLayout({
  title,
  intro,
  notice,
  children,
}: {
  title: string;
  intro?: ReactNode;
  /** A line above the title, such as what just happened. */
  notice?: ReactNode;
  children: ReactNode;
}) {
  return (
    <main id="main" className="relative isolate flex min-h-svh justify-center overflow-hidden px-5 pt-[10vh] pb-16">
      <div
        aria-hidden
        className="absolute -top-40 left-1/2 -z-10 size-[560px] -translate-x-1/2 rounded-full bg-primary/15 blur-3xl"
      />
      <div className="flex w-[400px] max-w-full flex-col gap-7 self-start rounded-3xl border border-border bg-card p-7 shadow-lift sm:p-9">
        <Logo />
        {notice}
        <div className="flex flex-col gap-2.5">
          <h1 className="text-[26px] leading-tight font-bold tracking-tight">{title}</h1>
          {intro && <p className="text-muted-foreground">{intro}</p>}
        </div>
        {children}
      </div>
    </main>
  );
}

/** A muted note under a form, separated by a hairline. */
export function AuthFootnote({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5 border-t border-border-soft pt-5 text-subtle-foreground">{children}</div>
  );
}
