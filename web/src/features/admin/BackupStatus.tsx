import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, failureMessage, type BackupInfo } from '@/api/client';
import { Button } from '@/components/ui/button';
import { formatBytes, formatWhen } from '@/lib/format';
import { PathPicker } from './PathPicker';
import { m } from '@/paraglide/messages';

const backupQuery = $api.queryOptions('get', '/admin/backup');

const kindLabel = {
  daily: m.settings_backup_kind_daily,
  manual: m.settings_backup_kind_manual,
  update: m.settings_backup_kind_update,
} as const;

/** Where the database is backed up, the copies there, and a copy made now. */
export function BackupStatus() {
  const { data: b } = useSuspenseQuery(backupQuery);
  const queryClient = useQueryClient();
  const [picking, setPicking] = useState(false);
  const set = { onSuccess: (data: BackupInfo) => queryClient.setQueryData(backupQuery.queryKey, data) };
  const setDir = $api.useMutation('put', '/admin/backup', {
    onSuccess: (data) => {
      set.onSuccess(data);
      setPicking(false);
    },
  });
  const run = $api.useMutation('post', '/admin/backup/run', set);
  const failed = setDir.error ?? run.error;
  const newest = b.copies[0];

  return (
    <div className="flex flex-col items-start gap-2">
      {b.dir ? (
        <>
          <span className="font-mono text-[13px] text-fg">{b.dir}</span>
          <span className="text-fg">
            {newest
              ? m.settings_backup_last({ when: formatWhen(newest.at), count: b.copies.length })
              : m.settings_backup_none_yet()}
          </span>
          {b.sameDisk && <p className="text-accent">{m.settings_backup_same_disk()}</p>}
          {b.lowSpace && <p className="text-accent">{m.settings_backup_low_space({ free: formatBytes(b.free) })}</p>}
          {b.lastError && <p className="text-accent">{failureMessage(b.lastError)}</p>}
        </>
      ) : (
        <p className="text-fg">{m.settings_backup_off()}</p>
      )}
      {failed && <p className="text-accent">{errorMessage(failed)}</p>}
      <div className="flex flex-wrap items-center gap-2">
        {b.dir && (
          <Button size="sm" disabled={run.isPending || b.running} onClick={() => run.mutate({})}>
            {run.isPending || b.running ? m.settings_backup_running() : m.settings_backup_now()}
          </Button>
        )}
        <Button variant={b.dir ? 'ghost' : 'primary'} size="sm" onClick={() => setPicking(true)}>
          {b.dir ? m.settings_backup_change() : m.settings_backup_choose()}
        </Button>
        {b.dir && (
          <Button
            variant="ghost"
            size="sm"
            disabled={setDir.isPending}
            onClick={() => setDir.mutate({ body: { dir: '' } })}
          >
            {m.settings_backup_turn_off()}
          </Button>
        )}
      </div>
      {b.copies.length > 0 && (
        <details className="text-[13px] text-fg-subtle">
          <summary className="cursor-pointer">{m.settings_backup_list()}</summary>
          <ul className="mt-2 flex flex-col gap-1">
            {b.copies.map((c) => (
              <li key={c.name} className="flex gap-3 tabular-nums">
                <span className="w-36">{formatWhen(c.at)}</span>
                <span className="w-20">{kindLabel[c.kind]()}</span>
                <span>{formatBytes(c.size)}</span>
              </li>
            ))}
          </ul>
        </details>
      )}
      <PathPicker
        open={picking}
        onClose={() => setPicking(false)}
        onChoose={(dir) => setDir.mutate({ body: { dir } })}
        accept="folder"
        title={m.settings_backup_pick_title()}
      />
    </div>
  );
}
