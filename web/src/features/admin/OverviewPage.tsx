import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { Card } from '@/components/ui/card';
import { cn } from 'cn';
import { Link, type LinkProps } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { $api } from '@/api/client';
import { adminWorksQuery } from '@/api/queries';
import { BookOpen, Box, TvMinimalPlay, User } from 'lucide-react';
import { formatBytes, formatClock, formatEpisode, formatWhen } from '@/lib/format';
import { getLocale } from '@/paraglide/runtime';
import { m } from '@/paraglide/messages';
import { AdminMenu } from './AdminNav';
import { AttentionList } from './AttentionList';
import { JobRow, useJobs } from './TasksPage';
import { pageTitle, sectionTitle } from '@/components/ui/headings';

/** Where the admin lands: the library at a glance, what needs them, the usual jobs, and what runs now. */
export function OverviewPage() {
  const { data: attention } = useSuspenseQuery($api.queryOptions('get', '/admin/attention'));
  const data = useJobs();
  const active = data.jobs.filter((j) => j.status === 'queued' || j.status === 'running');

  return (
    <div className="flex flex-col gap-10">
      <h1 className={cn(pageTitle, '-mb-4 max-lg:hidden')}>{m.admin_tab_overview()}</h1>
      <h1 className={cn(pageTitle, '-mb-4 max-lg:-order-2 lg:hidden')}>{m.nav_admin()}</h1>
      {/* On a phone this page is also the way into every other admin page. */}
      <AdminMenu className="lg:hidden" />
      <Stats />

      <WatchingNow />

      {/* On a phone, what needs doing comes before the menu. */}
      <section className={cn('flex flex-col gap-3', attention.items.length > 0 && 'max-lg:-order-1')}>
        <h2 className={sectionTitle}>{m.attention_title()}</h2>
        <AttentionList items={attention.items} />
      </section>

      <section className="flex flex-col gap-3 max-lg:hidden">
        <h2 className={sectionTitle}>{m.overview_actions()}</h2>
        <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
          <Action to="/admin/anime/import" icon={<TvMinimalPlay size={20} />} label={m.admin_import_anime()} />
          <Action to="/admin/manga/import" icon={<BookOpen size={20} />} label={m.overview_import_manga()} />
          <Action to="/admin/resources" icon={<Box size={20} />} label={m.admin_tab_resources()} />
          <Action to="/admin/users" icon={<User size={20} />} label={m.overview_invite()} />
        </div>
      </section>

      {active.length > 0 && (
        <section className="flex flex-col gap-3">
          <div className="flex items-baseline gap-4">
            <h2 className={cn('flex-1', sectionTitle)}>{m.overview_running()}</h2>
            <Link
              to="/admin/tasks"
              className="text-[13px] text-muted-foreground underline underline-offset-4 hover:text-foreground"
            >
              {m.overview_all_tasks()}
            </Link>
          </div>
          <Card render={<ul />} variant="list">
            {active.map((j) => (
              <JobRow key={j.id} job={j} />
            ))}
          </Card>
        </section>
      )}
    </div>
  );
}

/** Who is watching what, refreshed while the page is open; nothing when nobody is. */
function WatchingNow() {
  const { data } = useQuery({ ...$api.queryOptions('get', '/admin/watching'), refetchInterval: 15_000 });
  if (!data || data.items.length === 0) return null;
  return (
    <section className="flex flex-col gap-3">
      <div className="flex flex-col gap-0.5">
        <h2 className={sectionTitle}>{m.overview_watching()}</h2>
        <p className="text-[13px] text-subtle-foreground">{m.overview_watching_hint()}</p>
      </div>
      <Card render={<ul />} variant="list">
        {data.items.map((w) => (
          <li key={`${w.userId}-${w.workId}-${w.number}`} className="flex items-center gap-3 px-4 py-3">
            <span className="size-2 shrink-0 animate-pulse rounded-full bg-success" aria-hidden />
            <span className="font-medium">{w.user}</span>
            <Link
              to="/works/$workId"
              params={{ workId: w.workId }}
              className="min-w-0 flex-1 truncate text-muted-foreground hover:text-foreground hover:underline"
            >
              {w.title}
              {m.common_title_separator()}
              {formatEpisode(w.number)}
            </Link>
            <span className="shrink-0 text-[13px] text-subtle-foreground tabular-nums">
              {formatClock(w.position)} / {formatClock(w.duration)}
            </span>
          </li>
        ))}
      </Card>
    </section>
  );
}

const count = (n: number | undefined) => (n === undefined ? '—' : n.toLocaleString(getLocale()));

/** Five numbers that say how the server is doing; each loads on its own. */
function Stats() {
  const works = useQuery(adminWorksQuery);
  const manga = useQuery($api.queryOptions('get', '/admin/manga'));
  const resources = useQuery($api.queryOptions('get', '/resources', { params: { query: {} } }));
  const users = useQuery($api.queryOptions('get', '/admin/users'));
  const backup = useQuery($api.queryOptions('get', '/admin/backup'));
  const library = useQuery($api.queryOptions('get', '/admin/library'));
  const c = resources.data?.counts;
  const used = works.data?.reduce((sum, w) => sum + w.sizeBytes, 0);
  const free = library.data?.freeBytes;
  const last = backup.data?.copies[0];
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
      <Stat
        to="/admin/anime"
        label={m.overview_stat_anime()}
        value={count(works.data?.length)}
        hint={
          used !== undefined && free
            ? m.overview_stat_anime_hint({ used: formatBytes(used), free: formatBytes(free) })
            : undefined
        }
      />
      <Stat
        to="/admin/manga"
        label={m.overview_stat_manga()}
        value={count(manga.data?.length)}
        hint={
          manga.data &&
          m.overview_stat_manga_hint({
            volumes: manga.data.reduce((sum, s) => sum + s.volumes, 0).toLocaleString(getLocale()),
            used: formatBytes(manga.data.reduce((sum, s) => sum + s.sizeBytes, 0)),
          })
        }
      />
      <Stat
        to="/resources"
        label={m.overview_stat_resources()}
        value={count(c && c.software + c.book + c.music + c.other)}
        hint={
          resources.data &&
          m.overview_stat_resources_hint({
            used: formatBytes(resources.data.resources.reduce((sum, r) => sum + r.sizeBytes, 0)),
          })
        }
      />
      <Stat
        to="/admin/users"
        label={m.overview_stat_users()}
        value={count(users.data?.length)}
        hint={
          users.data &&
          m.overview_stat_users_hint({
            count: users.data.filter((u) => u.activeSessions > 0).length.toLocaleString(getLocale()),
          })
        }
      />
      <Stat
        to="/admin/settings"
        hash="system"
        label={m.overview_stat_backup()}
        value={
          !backup.data
            ? '—'
            : !backup.data.dir
              ? backup.data.heldDir
                ? m.overview_backup_held()
                : m.overview_backup_off()
              : last
                ? formatWhen(last.at)
                : m.overview_backup_none()
        }
        small
        wide
      />
    </div>
  );
}

function Stat({
  label,
  value,
  small,
  wide,
  hint,
  ...link
}: LinkProps & {
  label: string;
  value: string;
  small?: boolean;
  /** Across both columns on a phone, where it would be left alone in a row. */
  wide?: boolean;
  hint?: string;
}) {
  return (
    <Card
      render={<Link {...link} />}
      className={cn(
        'shadow-card flex flex-col gap-1 p-4 transition hover:-translate-y-0.5 hover:shadow-lift',
        wide && 'max-lg:col-span-2',
      )}
    >
      <span className="text-[13px] text-subtle-foreground">{label}</span>
      <span className={small ? 'text-lg font-semibold' : 'text-[28px] leading-tight font-bold tabular-nums'}>
        {value}
      </span>
      {hint && <span className="text-[12px] text-subtle-foreground">{hint}</span>}
    </Card>
  );
}

function Action({ icon, label, ...link }: LinkProps & { icon: ReactNode; label: string }) {
  return (
    <Card
      render={<Link {...link} />}
      className="shadow-card flex items-center gap-3 p-4 font-medium transition hover:-translate-y-0.5 hover:shadow-lift"
    >
      <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-primary/12 text-primary">{icon}</span>
      {label}
    </Card>
  );
}
