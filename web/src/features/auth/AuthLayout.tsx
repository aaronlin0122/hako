import type { ReactNode } from 'react';

/** The centred single column used by login, setup and invite pages. */
export function AuthLayout({ title, intro, children }: { title: string; intro?: ReactNode; children: ReactNode }) {
  return (
    <main className="flex min-h-svh justify-center px-6 pt-[12vh] pb-16">
      <div className="flex w-[380px] max-w-full flex-col gap-7">
        <span className="text-[26px] font-bold tracking-tight">hako</span>
        <div className="flex flex-col gap-2.5">
          <h1 className="text-[28px] leading-tight font-bold">{title}</h1>
          {intro && <p className="text-fg-muted">{intro}</p>}
        </div>
        {children}
      </div>
    </main>
  );
}

/** A muted note under a form, separated by a hairline. */
export function AuthFootnote({ children }: { children: ReactNode }) {
  return <div className="flex flex-col gap-1.5 border-t border-line-soft pt-5 text-fg-subtle">{children}</div>;
}
