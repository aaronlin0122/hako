import { Link, type LinkProps } from '@tanstack/react-router';
import { ChevronRight, type LucideIcon } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { cn } from 'cn';

export type NavPlace = {
  to: LinkProps['to'];
  label: string;
  icon: LucideIcon;
  count?: number;
  /** The number needs doing something about, so it takes the accent. */
  urgent?: boolean;
  exact?: boolean;
};

export type NavGroup = { label?: string; places: NavPlace[] };

function Count({ place }: { place: NavPlace }) {
  if (!place.count) return null;
  return (
    <Badge
      variant={place.urgent ? 'destructive' : 'secondary'}
      className={cn('min-w-5 px-1.5 font-semibold tabular-nums', !place.urgent && 'bg-accent')}
    >
      {place.count}
    </Badge>
  );
}

/** A section's pages down the side of a wide screen, the one shown filled in. */
export function SideNav({ label, groups, className }: { label: string; groups: NavGroup[]; className?: string }) {
  return (
    <nav aria-label={label} className={cn('flex flex-col gap-0.5', className)}>
      {groups.map((g, i) => (
        <div key={g.label ?? i} className="flex flex-col gap-0.5">
          {g.label && (
            <span className="px-3 pt-5 pb-1 text-[12px] font-medium tracking-wide text-subtle-foreground">
              {g.label}
            </span>
          )}
          {g.places.map((p) => (
            <Link
              key={p.to}
              to={p.to}
              activeOptions={{ exact: p.exact }}
              className="flex items-center gap-2.5 rounded-lg px-3 py-2 text-muted-foreground hover:bg-accent hover:text-foreground data-[status=active]:bg-muted data-[status=active]:font-semibold data-[status=active]:text-foreground"
            >
              <p.icon size={17} aria-hidden className="shrink-0" />
              <span className="flex-1">{p.label}</span>
              <Count place={p} />
            </Link>
          ))}
        </div>
      ))}
    </nav>
  );
}

/** The same pages as a phone lists them: grouped rows, each a tap into its page. */
export function NavMenu({ label, groups, className }: { label: string; groups: NavGroup[]; className?: string }) {
  return (
    <nav aria-label={label} className={cn('flex flex-col gap-5', className)}>
      {groups.map((g, i) => (
        <section key={g.label ?? i} className="flex flex-col gap-2">
          {g.label && <h2 className="px-1 text-[13px] font-medium text-subtle-foreground">{g.label}</h2>}
          <Card render={<ul />} variant="list">
            {g.places.map((p) => (
              <li key={p.to}>
                <Link to={p.to} className="flex min-h-13 items-center gap-3 px-4 py-2.5 active:bg-accent">
                  <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-primary/12 text-primary">
                    <p.icon size={17} aria-hidden />
                  </span>
                  <span className="flex-1 font-medium">{p.label}</span>
                  <Count place={p} />
                  <ChevronRight size={18} aria-hidden className="shrink-0 text-faint-foreground" />
                </Link>
              </li>
            ))}
          </Card>
        </section>
      ))}
    </nav>
  );
}
