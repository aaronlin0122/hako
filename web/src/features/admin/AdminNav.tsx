import { useQuery } from '@tanstack/react-query';
import { useMatchRoute } from '@tanstack/react-router';
import {
  BookOpen,
  ClipboardCheck,
  FolderInput,
  History,
  Link2,
  LayoutDashboard,
  ListTodo,
  PackagePlus,
  Settings,
  Shield,
  TvMinimalPlay,
  Users,
} from 'lucide-react';
import { $api } from '@/api/client';
import { NavMenu, SideNav, type NavGroup } from '@/components/ui/side-nav';
import { m } from '@/paraglide/messages';

/**
 * Every admin page, grouped as the sidebar and the phone menu show them,
 * with what waits on each. Looked at on every admin page, so things dropped
 * into the library and what needs the admin show up wherever they are.
 */
function useAdminPlaces(): NavGroup[] {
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
        { to: '/admin/roles', label: m.admin_tab_roles(), icon: Shield },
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

/** The admin's pages down the side of a wide screen. */
export function AdminSidebar({ className }: { className?: string }) {
  return <SideNav label={m.nav_admin()} groups={useAdminPlaces()} className={className} />;
}

/** The admin's pages as a phone lists them, on 後台 itself. */
export function AdminMenu({ className }: { className?: string }) {
  // 總覽 is the page this menu sits on.
  const groups = useAdminPlaces()
    .map((g) => ({ ...g, places: g.places.filter((p) => p.to !== '/admin') }))
    .filter((g) => g.places.length > 0);
  return <NavMenu label={m.nav_admin()} groups={groups} className={className} />;
}
