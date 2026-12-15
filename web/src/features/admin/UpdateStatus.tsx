import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { invalidatePaths, pageVersion } from '@/api/queries';
import { $api, errorMessage, failureMessage, type UpdateInfo } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { TextField } from '@/components/ui/text-field';
import { formatBytes, formatDate, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { updateQuery } from './settingsQueries';

// While an update downloads or the server restarts on it, look every second;
// while it waits for people to finish, every few.

/** A restart that takes longer than this probably did not happen. */
const restartSlowMs = 120_000;

/** The running version, and a newer one to install with one click. */
export function UpdateStatus() {
  const { data: u } = useSuspenseQuery(updateQuery);
  const queryClient = useQueryClient();
  const loaded = pageVersion(u.current);
  const [slow, setSlow] = useState(false);
  // What needs the admin's attention counts an update waiting or failing.
  const set = {
    onSuccess: (data: UpdateInfo) => {
      queryClient.setQueryData(updateQuery.queryKey, data);
      void invalidatePaths(queryClient, '/admin/attention');
    },
  };
  const install = $api.useMutation('post', '/admin/update/install', set);
  const check = $api.useMutation('post', '/admin/update/check', set);

  // The new version serves new pages: load them once it answers.
  useEffect(() => {
    if (u.current !== loaded) window.location.reload();
  }, [u.current, loaded]);
  useEffect(() => {
    if (u.state !== 'restarting') return;
    const timer = setTimeout(() => setSlow(true), restartSlowMs);
    return () => clearTimeout(timer);
  }, [u.state]);

  const busy = u.state === 'downloading' || u.state === 'waiting' || u.state === 'restarting';
  const failed = install.error ?? check.error;

  return (
    <div className="flex flex-col items-start gap-2">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-foreground">
        <span className="font-mono text-[13px]">{u.current}</span>
        {u.update && !busy && <span className="text-primary">{m.settings_update_new({ version: u.latest })}</span>}
        {u.managed && !u.update && u.latest && (
          <span className="text-subtle-foreground">{m.settings_update_latest()}</span>
        )}
        {u.update && u.url && (
          <a href={u.url} target="_blank" rel="noreferrer" className="text-[13px] underline underline-offset-4">
            {m.settings_update_notes()}
          </a>
        )}
      </div>
      {u.managed && !busy && (
        <div className="flex items-center gap-3 text-[13px] text-subtle-foreground">
          {u.checkedAt && <span>{m.settings_update_checked({ when: formatWhen(u.checkedAt) })}</span>}
          <Button variant="ghost" size="sm" disabled={check.isPending} onClick={() => check.mutate({})}>
            {check.isPending ? m.settings_update_checking() : m.settings_update_check()}
          </Button>
        </div>
      )}
      {u.state === 'downloading' && (
        <>
          <span className="text-foreground">
            {u.total > 0
              ? m.settings_update_downloading({ done: formatBytes(u.done), total: formatBytes(u.total) })
              : m.settings_update_downloading_size_unknown({ done: formatBytes(u.done) })}
          </span>
          {u.total > 0 && (
            <Progress
              aria-label={m.common_download_progress()}
              className="h-1.5 max-w-[320px] **:data-[slot=progress-indicator]:bg-foreground"
              value={(u.done / u.total) * 100}
            />
          )}
        </>
      )}
      {u.state === 'waiting' && (
        <div className="flex flex-wrap items-center gap-3">
          <span className="text-foreground">{m.settings_update_waiting({ count: u.active })}</span>
          <Button
            size="sm"
            variant="outline"
            disabled={install.isPending}
            onClick={() => install.mutate({ params: { query: { now: true } } })}
          >
            {m.settings_update_now()}
          </Button>
        </div>
      )}
      {u.state === 'restarting' && (
        <p className={slow ? 'text-destructive' : 'text-foreground'}>
          {slow ? m.settings_update_restart_slow() : m.settings_update_restarting()}
        </p>
      )}
      {u.error && u.state === 'failed' && <p className="text-destructive">{failureMessage(u.error)}</p>}
      {failed && <p className="text-destructive">{errorMessage(failed)}</p>}
      {u.update && !busy && (
        <>
          <Button size="sm" disabled={install.isPending} onClick={() => install.mutate({})}>
            {m.settings_update_install()}
          </Button>
          <p className="text-[13px] text-subtle-foreground">
            {u.active > 0 ? m.settings_update_install_hint_busy({ count: u.active }) : m.settings_update_install_hint()}
          </p>
        </>
      )}
    </div>
  );
}

const createTokenURL = 'https://github.com/settings/personal-access-tokens/new';

/**
 * The token that lets hako see its releases (the repository is private), as
 * its own row of the system list, apart from the update buttons. Asked for
 * when GitHub does not show them; otherwise shown with its expiry.
 */
export function UpdateToken() {
  const { data: u } = useSuspenseQuery(updateQuery);
  const queryClient = useQueryClient();
  const busy = u.state === 'downloading' || u.state === 'waiting' || u.state === 'restarting';
  if (!u.managed || busy || (!u.tokenSet && !u.tokenNeeded)) return null;
  return (
    <>
      <dt>{m.settings_update_token()}</dt>
      <dd>
        <TokenEditor
          update={u}
          onSaved={(data) => {
            queryClient.setQueryData(updateQuery.queryKey, data);
            void invalidatePaths(queryClient, '/admin/attention');
          }}
        />
      </dd>
    </>
  );
}

type TokenEditorProps = { update: UpdateInfo; onSaved: (data: UpdateInfo) => void };

function TokenEditor({ update: u, onSaved }: TokenEditorProps) {
  const [editing, setEditing] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [token, setToken] = useState('');
  const save = $api.useMutation('put', '/admin/update/token', {
    onSuccess: (data) => {
      onSaved(data);
      setToken('');
      setEditing(false);
    },
  });

  if (u.tokenSet && !u.tokenNeeded && !editing) {
    return (
      <div className="flex flex-col items-start gap-2.5">
        <span className={u.tokenExpiring ? 'text-destructive' : 'text-foreground'}>
          {u.tokenExpires
            ? u.tokenExpiring
              ? m.settings_update_token_expiring({ date: formatDate(u.tokenExpires) })
              : m.settings_update_token_until({ date: formatDate(u.tokenExpires) })
            : m.settings_update_token_set()}
        </span>
        {removing ? (
          <div className="flex flex-wrap items-center gap-3">
            <span className="text-[13px] text-subtle-foreground">{m.settings_update_token_remove_confirm()}</span>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                setRemoving(false);
                save.reset();
              }}
            >
              {m.common_cancel()}
            </Button>
            <Button size="sm" disabled={save.isPending} onClick={() => save.mutate({ body: { token: '' } })}>
              {m.settings_update_token_remove()}
            </Button>
            {save.isError && (
              <p role="alert" className="basis-full text-[13px] text-destructive">
                {errorMessage(save.error)}
              </p>
            )}
          </div>
        ) : (
          <div className="flex flex-wrap gap-3">
            <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
              {m.settings_update_token_change()}
            </Button>
            <Button size="sm" variant="outline" onClick={() => setRemoving(true)}>
              {m.settings_update_token_remove()}
            </Button>
          </div>
        )}
      </div>
    );
  }
  if (!u.tokenNeeded && !editing) return null;

  return (
    <form
      className="flex w-full max-w-[520px] flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ body: { token: token.trim() } });
      }}
    >
      {/* Changed by choice, the token in use still works: nothing to warn of. */}
      {u.tokenNeeded && (
        <p className="text-foreground">
          {u.tokenSet ? m.settings_update_token_expired() : m.settings_update_token_needed()}
        </p>
      )}
      <a
        href={createTokenURL}
        target="_blank"
        rel="noreferrer"
        className="self-start text-[13px] underline underline-offset-4"
      >
        {m.settings_update_token_create()}
      </a>
      <div className="flex items-start gap-2">
        <TextField
          label={m.settings_update_token()}
          type="password"
          autoComplete="off"
          mono
          className="flex-1"
          value={token}
          onValueChange={setToken}
          hint={m.settings_update_token_hint()}
          error={save.isError ? errorMessage(save.error) : undefined}
        />
        <Button type="submit" className="mt-[27px] h-11" disabled={!token.trim() || save.isPending}>
          {save.isPending ? m.settings_update_checking() : m.common_save()}
        </Button>
      </div>
      {editing && !u.tokenNeeded && (
        <Button
          variant="outline"
          size="sm"
          className="self-start"
          onClick={() => {
            setEditing(false);
            setToken('');
            save.reset();
          }}
        >
          {m.common_cancel()}
        </Button>
      )}
    </form>
  );
}
