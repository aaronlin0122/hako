import { useQuery } from '@tanstack/react-query';
import { Link, useMatchRoute, type LinkProps } from '@tanstack/react-router';
import {
  BookOpen,
  ChevronRight,
  ClipboardCheck,
  FolderInput,
  History,
  Link2,
  LayoutDashboard,
  ListTodo,
  PackagePlus,
  Settings,
  TvMinimalPlay,
  Users,
  type LucideIcon,
} from 'lucide-react';
import { $api } from '@/api/client';
import { Badge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';

type Place = {
  to: LinkProps['to'];
  label: string;
  icon: LucideIcon;
  count?: number;
  /** The number needs the admin, so it takes the accent. */
  urgent?: boolean;
  exact?: boolean;
};

/**
 * Every admin page, grouped as the sidebar and the phone menu show them,
 * with what waits on each. Looked at on every admin page, so things dropped
 * into the library and what needs the admin show up wherever they are.
 */
function useAdminPlaces(): { label?: string; places: Place[] }[] {
  const inbox = useQuery({ ...$api.queryOptions('get', '/admin/inbox'), staleTime: 30_000 });
  const attention = useQuery({ ...$api.queryOptions('get', '/admin/attention'), staleTime: 30_000 });
  const items = attention.data?.items ?? [];
  const waiting = (kind: string) => items.find((a) => a.kind === kind)?.count ?? 0;
  return [
    {
      places: [
        {
          to: '/admin',
          label: m.admin_tab_overview(),
          icon: LayoutDashboard,
          count: items.length,
          urgent: true,
          exact: true,
        },
      ],
    },
    {
      label: m.admin_group_content(),
      places: [
        { to: '/admin/anime', label: m.admin_tab_anime(), icon: TvMinimalPlay },
        { to: '/admin/manga', label: m.admin_tab_manga(), icon: BookOpen },
        { to: '/admin/resources', label: m.admin_tab_resources(), icon: PackagePlus },
        {
          to: '/admin/inbox',
          label: m.admin_tab_inbox(),
          icon: FolderInput,
          count: inbox.data?.entries.filter((e) => !e.skipped).length,
        },
        {
          to: '/admin/review',
          label: m.admin_tab_review(),
          icon: ClipboardCheck,
          count: waiting('reviews_waiting'),
          urgent: true,
        },
      ],
    },
    {
      label: m.admin_group_people(),
      places: [
        { to: '/admin/users', label: m.admin_tab_users(), icon: Users },
        { to: '/admin/shares', label: m.admin_tab_shares(), icon: Link2 },
        { to: '/admin/activity', label: m.admin_tab_activity(), icon: History },
      ],
    },
    {
      label: m.admin_group_system(),
      places: [
        { to: '/admin/tasks', label: m.admin_tab_tasks(), icon: ListTodo, count: waiting('jobs_failed'), urgent: true },
        { to: '/admin/settings', label: m.admin_tab_settings(), icon: Settings },
      ],
    },
  ];
}

/** The name of the admin page being shown, for the browser tab; none on 總覽. */
export function useAdminPageName(): string | undefined {
  const matchRoute = useMatchRoute();
  const place = useAdminPlaces()
    .flatMap((g) => g.places)
    .find((p) => p.to !== '/admin' && matchRoute({ to: p.to, fuzzy: true }));
  return place?.label;
}

function Count({ place }: { place: Place }) {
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

/** The admin's pages down the side of a wide screen. */
export function AdminSidebar({ className }: { className?: string }) {
  const groups = useAdminPlaces();
  return (
    <nav aria-label={m.nav_admin()} className={cn('flex flex-col gap-0.5', className)}>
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

/** The admin's pages as a phone lists them: grouped rows, each a tap into its page. */
export function AdminMenu({ className }: { className?: string }) {
  // 總覽 is the page this menu sits on.
  const groups = useAdminPlaces()
    .map((g) => ({ ...g, places: g.places.filter((p) => p.to !== '/admin') }))
    .filter((g) => g.places.length > 0);
  return (
    <nav aria-label={m.nav_admin()} className={cn('flex flex-col gap-5', className)}>
      {groups.map((g) => (
        <section key={g.label} className="flex flex-col gap-2">
          <h2 className="px-1 text-[13px] font-medium text-subtle-foreground">{g.label}</h2>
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
