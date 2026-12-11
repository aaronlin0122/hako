import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { $api, errorMessage, failureMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { formatBytes, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';

// While an update downloads or the server restarts on it, look every second.
// The server is unreachable for a moment during the restart; the last answer
// still says restarting, so it keeps looking.
const updateQuery = $api.queryOptions('get', '/admin/update', undefined, {
  refetchInterval: (q) => {
    const state = q.state.data?.state;
    return state === 'downloading' || state === 'restarting' ? 1000 : false;
  },
});

/** A restart that takes longer than this probably did not happen. */
const restartSlowMs = 120_000;

/** The running version, and a newer one to install with one click. */
export function UpdateStatus() {
  const { data: u } = useSuspenseQuery(updateQuery);
  const queryClient = useQueryClient();
  const [pageVersion] = useState(u.current);
  const [slow, setSlow] = useState(false);
  const set = { onSuccess: (data: typeof u) => queryClient.setQueryData(updateQuery.queryKey, data) };
  const install = $api.useMutation('post', '/admin/update/install', set);
  const check = $api.useMutation('post', '/admin/update/check', set);

  // The new version serves new pages: load them once it answers.
  useEffect(() => {
    if (u.current !== pageVersion) window.location.reload();
  }, [u.current, pageVersion]);
  useEffect(() => {
    if (u.state !== 'restarting') return;
    const timer = setTimeout(() => setSlow(true), restartSlowMs);
    return () => clearTimeout(timer);
  }, [u.state]);

  const busy = u.state === 'downloading' || u.state === 'restarting';
  const failed = install.error ?? check.error;

  return (
    <div className="flex flex-col items-start gap-2">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-fg">
        <span className="font-mono text-[13px]">{u.current}</span>
        {u.update && !busy && <span className="text-accent">{m.settings_update_new({ version: u.latest })}</span>}
        {u.managed && !u.update && u.latest && <span className="text-fg-subtle">{m.settings_update_latest()}</span>}
        {u.update && u.url && (
          <a href={u.url} target="_blank" rel="noreferrer" className="text-[13px] underline underline-offset-4">
            {m.settings_update_notes()}
          </a>
        )}
      </div>
      {u.state === 'downloading' && (
        <>
          <span className="text-fg">
            {u.total > 0
              ? m.settings_update_downloading({ done: formatBytes(u.done), total: formatBytes(u.total) })
              : m.settings_update_downloading_size_unknown({ done: formatBytes(u.done) })}
          </span>
          {u.total > 0 && (
            <progress className="h-1.5 w-full max-w-[320px] accent-primary" max={u.total} value={u.done} />
          )}
        </>
      )}
      {u.state === 'restarting' && (
        <p className={slow ? 'text-accent' : 'text-fg'}>
          {slow ? m.settings_update_restart_slow() : m.settings_update_restarting()}
        </p>
      )}
      {u.error && u.state === 'failed' && <p className="text-accent">{failureMessage(u.error)}</p>}
      {failed && <p className="text-accent">{errorMessage(failed)}</p>}
      {u.update && !busy && u.installable && (
        <>
          <Button size="sm" disabled={install.isPending} onClick={() => install.mutate({})}>
            {m.settings_update_install()}
          </Button>
          <p className="text-[13px] text-fg-subtle">{m.settings_update_install_hint()}</p>
        </>
      )}
      {u.update && !u.installable && <p className="text-[13px] text-fg-subtle">{m.settings_update_manual()}</p>}
      {u.managed && !busy && (
        <div className="flex items-center gap-3 text-[13px] text-fg-subtle">
          {u.checkedAt && <span>{m.settings_update_checked({ when: formatWhen(u.checkedAt) })}</span>}
          <Button variant="ghost" size="sm" disabled={check.isPending} onClick={() => check.mutate({})}>
            {check.isPending ? m.settings_update_checking() : m.settings_update_check()}
          </Button>
        </div>
      )}
    </div>
  );
}
