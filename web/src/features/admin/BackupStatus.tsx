import { invalidatePaths } from '@/api/queries';
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { useEffect, useState } from 'react';
import { $api, errorMessage, failureMessage, type BackupCopy, type BackupInfo } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { formatBytes, formatWhen } from '@/lib/format';
import { useArmed } from '@/lib/use-armed';
import { PathPicker } from './PathPicker';
import { m } from '@/paraglide/messages';
import { useAttentionAfter } from './use-attention-after';
import { backupQuery } from './settingsQueries';

const kindLabel = {
  daily: m.settings_backup_kind_daily,
  manual: m.settings_backup_kind_manual,
  update: m.settings_backup_kind_update,
} as const;

/** Where the database is backed up, the copies there, and a copy made now. */
export function BackupStatus() {
  const { data: b } = useSuspenseQuery(backupQuery);
  const queryClient = useQueryClient();
  useAttentionAfter(Number(b.running) + Number(b.resources.running));
  const [picking, setPicking] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [restoring, setRestoring] = useState<BackupCopy>();
  // What needs the admin's attention counts a backup that is off or failing.
  const set = {
    onSuccess: (data: BackupInfo) => {
      queryClient.setQueryData(backupQuery.queryKey, data);
      void invalidatePaths(queryClient, '/admin/attention');
    },
  };
  const setDir = $api.useMutation('put', '/admin/backup', {
    onSuccess: (data) => {
      set.onSuccess(data);
      setPicking(false);
    },
  });
  const run = $api.useMutation('post', '/admin/backup/run', set);
  // What the latest attempt said: an older failure is not shown after a success.
  const failed = (setDir.submittedAt > run.submittedAt ? setDir : run).error;
  const newest = b.copies[0];

  return (
    <div className="flex flex-col items-start gap-2">
      {b.dir ? (
        <>
          <span className="font-mono text-[13px] wrap-anywhere text-foreground">{b.dir}</span>
          <span className="text-foreground">
            {newest
              ? m.settings_backup_last({ when: formatWhen(newest.at), count: b.copies.length })
              : m.settings_backup_none_yet()}
            <InfoTip>{m.settings_backup_more()}</InfoTip>
          </span>
          {b.sameDisk && <p className="text-destructive">{m.settings_backup_same_disk()}</p>}
          {b.lowSpace && (
            <p className="text-destructive">{m.settings_backup_low_space({ free: formatBytes(b.free) })}</p>
          )}
          {b.lastError && <p className="text-destructive">{failureMessage(b.lastError)}</p>}
        </>
      ) : b.heldDir ? (
        <>
          <p className="text-destructive">{m.settings_backup_held()}</p>
          <span className="font-mono text-[13px] wrap-anywhere text-foreground">{b.heldDir}</span>
        </>
      ) : (
        <p className="text-foreground">
          {m.settings_backup_off()}
          <InfoTip>{m.settings_backup_more()}</InfoTip>
        </p>
      )}
      {failed && <p className="text-destructive">{errorMessage(failed)}</p>}
      {stopping ? (
        <div className="flex flex-wrap items-center gap-3">
          <span className="text-[13px] text-subtle-foreground">{m.settings_backup_turn_off_confirm()}</span>
          <Button size="sm" variant="outline" onClick={() => setStopping(false)}>
            {m.common_cancel()}
          </Button>
          <Button
            size="sm"
            disabled={setDir.isPending}
            onClick={() => setDir.mutate({ body: { dir: '' } }, { onSuccess: () => setStopping(false) })}
          >
            {m.settings_backup_turn_off()}
          </Button>
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-3">
          {!b.dir && b.heldDir && (
            <Button size="sm" disabled={setDir.isPending} onClick={() => setDir.mutate({ body: { dir: b.heldDir! } })}>
              {m.settings_backup_resume()}
            </Button>
          )}
          {b.dir && (
            <Button size="sm" disabled={run.isPending || b.running} onClick={() => run.mutate({})}>
              {run.isPending || b.running ? m.settings_backup_running() : m.settings_backup_now()}
            </Button>
          )}
          <Button
            variant={b.dir || b.heldDir ? 'outline' : 'default'}
            size="sm"
            onClick={() => {
              setDir.reset();
              setPicking(true);
            }}
          >
            {b.dir ? m.settings_backup_change() : m.settings_backup_choose()}
          </Button>
          {b.dir && (
            <Button variant="outline" size="sm" onClick={() => setStopping(true)}>
              {m.settings_backup_turn_off()}
            </Button>
          )}
        </div>
      )}
      {b.dir && <ResourceMirror b={b} onSaved={set.onSuccess} />}
      {b.dir && <BackupPassphrase b={b} onSaved={set.onSuccess} />}
      {b.restored && (
        <p className="text-[13px] wrap-anywhere text-subtle-foreground">
          {m.settings_backup_restored({ when: formatWhen(b.restored.at), aside: b.restored.aside })}
        </p>
      )}
      {b.restoreError && (
        <p className="text-destructive">
          {m.settings_backup_restore_failed({ reason: failureMessage(b.restoreError) })}
        </p>
      )}
      {b.restorePending && <RestorePending />}
      {b.copies.length > 0 && !b.restorePending && (
        <Collapsible className="text-[13px] text-subtle-foreground">
          <CollapsibleTrigger>{m.settings_backup_list()}</CollapsibleTrigger>
          <CollapsibleContent>
            <ul className="mt-2 flex flex-col">
              {b.copies.map((c) => (
                <li key={c.name} className="flex flex-wrap items-center gap-x-3 py-0.5 tabular-nums">
                  <span className="sm:w-36">{formatWhen(c.at)}</span>
                  <span className="sm:w-20">{kindLabel[c.kind]()}</span>
                  <span className="sm:w-20">{formatBytes(c.size)}</span>
                  <Button size="sm" variant="ghost" onClick={() => setRestoring(c)}>
                    {m.settings_backup_restore()}
                  </Button>
                </li>
              ))}
            </ul>
          </CollapsibleContent>
        </Collapsible>
      )}
      {restoring && <RestoreDialog copy={restoring} onClose={() => setRestoring(undefined)} />}
      <PathPicker
        open={picking}
        onClose={() => {
          setPicking(false);
          setDir.reset();
        }}
        onChoose={(dir) => setDir.mutate({ body: { dir } })}
        accept="folder"
        title={m.settings_backup_pick_title()}
        error={setDir.error}
        busy={setDir.isPending}
      />
    </div>
  );
}

/** A restore waits for the next start: hako is restarting, or must be. */
function RestorePending() {
  const queryClient = useQueryClient();
  const cancel = $api.useMutation('delete', '/admin/backup/restore', {
    onSuccess: () => queryClient.invalidateQueries({ queryKey: backupQuery.queryKey }),
  });
  return (
    <div className="flex flex-wrap items-center gap-3">
      <p className="text-primary">{m.settings_backup_restore_pending()}</p>
      <Button size="sm" variant="ghost" disabled={cancel.isPending} onClick={() => cancel.mutate({})}>
        {m.common_cancel()}
      </Button>
      {cancel.isError && (
        <p role="alert" className="basis-full text-destructive">
          {errorMessage(cancel.error)}
        </p>
      )}
    </div>
  );
}

type RestoreDialogProps = { copy: BackupCopy; onClose: () => void };

/** Confirms a restore, then waits for hako to come back. */
function RestoreDialog({ copy, onClose }: RestoreDialogProps) {
  const queryClient = useQueryClient();
  const restore = $api.useMutation('post', '/admin/backup/restore');
  const restarting = restore.data?.restarting;
  // A copy made on another computer asks for its backup password.
  const [passphrase, setPassphrase] = useState('');
  const [asksPassphrase, setAsksPassphrase] = useState(false);
  const code = restore.error && 'code' in restore.error ? restore.error.code : undefined;
  if (!asksPassphrase && (code === 'backup_passphrase_needed' || code === 'backup_passphrase_wrong')) {
    setAsksPassphrase(true);
  }

  // Once hako answers again after the restart, the page starts afresh. The
  // hako before the restart still says the restore is pending, so an answer
  // from it is not taken for the new one; neither is a proxy's 502.
  useEffect(() => {
    if (!restarting) return;
    const timer = setInterval(async () => {
      try {
        const res = await fetch('/api/admin/backup', { cache: 'no-store' });
        // Signed out: the restored database does not know this session.
        if (res.status === 401 || res.status === 403) location.reload();
        if (!res.ok) return;
        const status = (await res.json()) as { restorePending?: boolean };
        if (status.restorePending === false) location.reload();
      } catch {
        // Still down.
      }
    }, 1500);
    return () => clearInterval(timer);
  }, [restarting]);

  return (
    <Dialog open onOpenChange={(o) => !o && !restarting && onClose()} disablePointerDismissal={restarting}>
      <DialogContent showCloseButton={!restarting}>
        <DialogHeader>
          <DialogTitle>{m.settings_backup_restore_title()}</DialogTitle>
        </DialogHeader>
        {restarting ? (
          <p>{m.settings_backup_restore_restarting()}</p>
        ) : restore.isSuccess ? (
          <>
            <p>{m.settings_backup_restore_manual()}</p>
            <div className="flex justify-end">
              <Button
                onClick={() => {
                  void queryClient.invalidateQueries({ queryKey: backupQuery.queryKey });
                  onClose();
                }}
              >
                {m.common_done()}
              </Button>
            </div>
          </>
        ) : (
          <>
            <p>{m.settings_backup_restore_explain({ when: formatWhen(copy.at) })}</p>
            <form
              className="flex flex-col gap-4"
              onSubmit={(e) => {
                e.preventDefault();
                restore.mutate({ body: { name: copy.name, passphrase: asksPassphrase ? passphrase : undefined } });
              }}
            >
              {asksPassphrase ? (
                <TextField
                  label={m.settings_backup_passphrase_label()}
                  type="password"
                  autoComplete="off"
                  autoFocus
                  value={passphrase}
                  onValueChange={setPassphrase}
                  error={restore.error ? errorMessage(restore.error) : undefined}
                />
              ) : (
                restore.error && <p className="text-destructive">{errorMessage(restore.error)}</p>
              )}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" onClick={onClose}>
                  {m.common_cancel()}
                </Button>
                <Button
                  type="submit"
                  variant="destructive"
                  disabled={restore.isPending || (asksPassphrase && !passphrase)}
                >
                  {m.settings_backup_restore_confirm()}
                </Button>
              </div>
            </form>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

/** The opt-in copy of the resource files into the backup folder. */
function ResourceMirror({ b, onSaved }: { b: BackupInfo; onSaved: (data: BackupInfo) => void }) {
  const r = b.resources;
  const toggle = $api.useMutation('put', '/admin/backup/resources', { onSuccess: onSaved });
  return (
    <div className="mt-1 flex flex-col gap-1">
      <Label className="cursor-pointer gap-2.5 font-normal">
        <Checkbox
          checked={r.on}
          disabled={toggle.isPending}
          onCheckedChange={(on) => toggle.mutate({ body: { on } })}
        />
        {m.settings_backup_resources()}
      </Label>
      <p className="pl-7.5 text-[13px] text-subtle-foreground">
        {r.running
          ? m.settings_backup_resources_running()
          : r.on && r.synced
            ? m.settings_backup_resources_synced({ when: formatWhen(r.synced) })
            : m.settings_backup_resources_hint()}
        <InfoTip>{m.settings_backup_resources_more()}</InfoTip>
      </p>
      {r.on && r.error && <p className="pl-7.5 text-destructive">{failureMessage(r.error)}</p>}
      {toggle.error && <p className="pl-7.5 text-destructive">{errorMessage(toggle.error)}</p>}
    </div>
  );
}

/** The backup password, which lets the copies be restored on another computer. */
function BackupPassphrase({ b, onSaved }: { b: BackupInfo; onSaved: (data: BackupInfo) => void }) {
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [passphrase, setPassphrase] = useState('');
  const [again, setAgain] = useState('');
  // Copies made after removing it no longer leave this computer: the first tap asks.
  const [confirming, setConfirming] = useArmed<true>();
  const close = () => {
    setEditing(false);
    setPassphrase('');
    setAgain('');
  };
  const save = $api.useMutation('put', '/admin/backup/passphrase', {
    onSuccess: (data) => {
      onSaved(data);
      close();
      // The copy that carries it has started: show it running.
      void queryClient.invalidateQueries({ queryKey: backupQuery.queryKey });
    },
  });
  const remove = $api.useMutation('delete', '/admin/backup/passphrase', { onSuccess: onSaved });
  const mismatch = again !== '' && again !== passphrase;

  return (
    <div className="mt-1 flex w-full flex-col items-start gap-2">
      <p className={b.passphrase ? 'text-foreground' : 'text-destructive'}>
        {b.passphrase ? m.settings_backup_passphrase_set() : m.settings_backup_passphrase_unset()}
        <InfoTip>{m.settings_backup_passphrase_more()}</InfoTip>
      </p>
      {editing ? (
        <form
          className="flex w-full max-w-md flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({ body: { passphrase } });
          }}
        >
          <TextField
            label={m.settings_backup_passphrase_label()}
            type="password"
            autoComplete="new-password"
            autoFocus
            value={passphrase}
            onValueChange={setPassphrase}
            hint={m.settings_backup_passphrase_hint()}
          />
          <TextField
            label={m.settings_backup_passphrase_again()}
            type="password"
            autoComplete="new-password"
            value={again}
            onValueChange={setAgain}
            error={
              mismatch ? m.settings_backup_passphrase_mismatch() : save.isError ? errorMessage(save.error) : undefined
            }
          />
          <div className="flex gap-2">
            <Button type="submit" size="sm" disabled={!passphrase || again !== passphrase || save.isPending}>
              {save.isPending ? m.common_saving() : m.common_save()}
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => {
                save.reset();
                close();
              }}
            >
              {m.common_cancel()}
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap items-center gap-3">
          <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
            {b.passphrase ? m.settings_backup_passphrase_change() : m.settings_backup_passphrase_add()}
          </Button>
          {b.passphrase && (
            <Button
              size="sm"
              variant="ghost"
              disabled={remove.isPending}
              onClick={() => (confirming ? remove.mutate({}) : setConfirming(true))}
              onBlur={() => setConfirming(undefined)}
            >
              {confirming ? m.common_confirm_remove() : m.settings_backup_passphrase_remove()}
            </Button>
          )}
        </div>
      )}
      {remove.error && <p className="text-destructive">{errorMessage(remove.error)}</p>}
    </div>
  );
}
