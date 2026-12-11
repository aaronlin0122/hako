import { useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { m } from '@/paraglide/messages';
import { AttentionList } from './AttentionList';
import { JobRow, jobsQuery } from './TasksPage';

const action =
  'inline-flex h-10 items-center rounded-lg border border-line bg-bg px-4 font-medium text-fg hover:bg-hover';

/** Where the admin lands: what needs them, the usual jobs, and what runs now. */
export function OverviewPage() {
  const { data: attention } = useSuspenseQuery($api.queryOptions('get', '/admin/attention'));
  const { data } = useSuspenseQuery(jobsQuery);
  const active = data.jobs.filter((j) => j.status === 'queued' || j.status === 'running');

  return (
    <div className="flex max-w-[880px] flex-col gap-10">
      <section className="flex flex-col gap-3">
        <h2 className="text-xl font-semibold">{m.attention_title()}</h2>
        <AttentionList items={attention.items} />
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="text-xl font-semibold">{m.overview_actions()}</h2>
        <div className="flex flex-wrap gap-3">
          <Link to="/admin/anime/import" className={action}>
            {m.admin_import_anime()}
          </Link>
          <Link to="/admin/resources" className={action}>
            {m.admin_tab_resources()}
          </Link>
          <Link to="/admin/anime" className={action}>
            {m.overview_manage_anime()}
          </Link>
          <Link to="/admin/users" className={action}>
            {m.overview_invite()}
          </Link>
        </div>
      </section>

      {active.length > 0 && (
        <section className="flex flex-col gap-3">
          <div className="flex items-baseline gap-4">
            <h2 className="flex-1 text-xl font-semibold">{m.overview_running()}</h2>
            <Link to="/admin/tasks" className="text-[13px] text-fg-muted underline underline-offset-4 hover:text-fg">
              {m.overview_all_tasks()}
            </Link>
          </div>
          <ul className="flex flex-col">
            {active.map((j) => (
              <JobRow key={j.id} job={j} />
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
