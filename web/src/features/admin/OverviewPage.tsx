import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { card, cardList } from '@/components/ui/card';
import { Link, type LinkProps } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { $api } from '@/api/client';
import { IconAnime, IconBox, IconUser } from '@/components/ui/icons';
import { formatWhen } from '@/lib/format';
import { getLocale } from '@/paraglide/runtime';
import { m } from '@/paraglide/messages';
import { AttentionList } from './AttentionList';
import { JobRow, jobsQuery } from './TasksPage';

/** Where the admin lands: the library at a glance, what needs them, the usual jobs, and what runs now. */
export function OverviewPage() {
  const { data: attention } = useSuspenseQuery($api.queryOptions('get', '/admin/attention'));
  const { data } = useSuspenseQuery(jobsQuery);
  const active = data.jobs.filter((j) => j.status === 'queued' || j.status === 'running');

  return (
    <div className="flex max-w-[960px] flex-col gap-10">
      <Stats />

      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold">{m.attention_title()}</h2>
        <AttentionList items={attention.items} />
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold">{m.overview_actions()}</h2>
        <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
          <Action to="/admin/anime/import" icon={<IconAnime />} label={m.admin_import_anime()} />
          <Action to="/admin/resources" icon={<IconBox />} label={m.admin_tab_resources()} />
          <Action to="/admin/anime" icon={<IconAnime />} label={m.overview_manage_anime()} />
          <Action to="/admin/users" icon={<IconUser />} label={m.overview_invite()} />
        </div>
      </section>

      {active.length > 0 && (
        <section className="flex flex-col gap-3">
          <div className="flex items-baseline gap-4">
            <h2 className="flex-1 text-lg font-semibold">{m.overview_running()}</h2>
            <Link to="/admin/tasks" className="text-[13px] text-fg-muted underline underline-offset-4 hover:text-fg">
              {m.overview_all_tasks()}
            </Link>
          </div>
          <ul className={cardList}>
            {active.map((j) => (
              <JobRow key={j.id} job={j} />
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

const count = (n: number | undefined) => (n === undefined ? '—' : n.toLocaleString(getLocale()));

/** Four numbers that say how the server is doing; each loads on its own. */
function Stats() {
  const works = useQuery($api.queryOptions('get', '/admin/anime/works'));
  const resources = useQuery($api.queryOptions('get', '/resources', { params: { query: {} } }));
  const users = useQuery($api.queryOptions('get', '/admin/users'));
  const backup = useQuery($api.queryOptions('get', '/admin/backup'));
  const c = resources.data?.counts;
  const last = backup.data?.copies[0];
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Stat to="/admin/anime" label={m.overview_stat_anime()} value={count(works.data?.length)} />
      <Stat
        to="/resources"
        label={m.overview_stat_resources()}
        value={count(c && c.software + c.book + c.music + c.other)}
      />
      <Stat to="/admin/users" label={m.overview_stat_users()} value={count(users.data?.length)} />
      <Stat
        to="/admin/settings"
        hash="system"
        label={m.overview_stat_backup()}
        value={
          !backup.data
            ? '—'
            : !backup.data.dir
              ? m.overview_backup_off()
              : last
                ? formatWhen(last.at)
                : m.overview_backup_none()
        }
        small
      />
    </div>
  );
}

function Stat({ label, value, small, ...link }: LinkProps & { label: string; value: string; small?: boolean }) {
  return (
    <Link
      {...link}
      className={`${card} shadow-card flex flex-col gap-1 p-4 transition hover:-translate-y-0.5 hover:shadow-lift`}
    >
      <span className="text-[13px] text-fg-subtle">{label}</span>
      <span className={small ? 'text-lg font-semibold' : 'text-[28px] leading-tight font-bold tabular-nums'}>
        {value}
      </span>
    </Link>
  );
}

function Action({ icon, label, ...link }: LinkProps & { icon: ReactNode; label: string }) {
  return (
    <Link
      {...link}
      className={`${card} shadow-card flex items-center gap-3 p-4 font-medium transition hover:-translate-y-0.5 hover:shadow-lift`}
    >
      <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-accent/12 text-accent">{icon}</span>
      {label}
    </Link>
  );
}
