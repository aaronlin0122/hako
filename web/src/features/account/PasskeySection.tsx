import { Facts } from '@/components/ui/facts';
import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { useState, type ReactNode } from 'react';
import { useArmed } from '@/lib/use-armed';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths, statusQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { formatWhen } from '@/lib/format';
import { createPasskey, passkeyError, passkeysSupported } from '@/lib/passkey';
import { deviceName } from './device';
import { ParaglideMessage } from '@inlang/paraglide-js-react';
import { sectionTitle } from '@/components/ui/headings';
import { m } from '@/paraglide/messages';
import { passkeysQuery, twoFactorQuery } from './queries';

/** Passkeys: log in with the phone's or computer's lock instead of a password. */
export function PasskeySection() {
  const { data } = useSuspenseQuery(passkeysQuery);
  const queryClient = useQueryClient();
  const remove = $api.useMutation('delete', '/auth/passkeys/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/auth/passkeys'),
  });
  // Removing one cannot be undone and the button sits beside the row: a second tap confirms.
  const [confirming, setConfirming] = useArmed<number>();

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.passkey_title()}</h2>
        <p className="text-subtle-foreground">
          {m.passkey_intro()}
          <InfoTip>{m.passkey_more()}</InfoTip>
        </p>
      </div>
      {data.passkeys.length > 0 && (
        <ul className="flex flex-col">
          {data.passkeys.map((p) => (
            <li key={p.id} className="flex items-center gap-4 border-b border-border-soft py-3 last:border-b-0">
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="font-medium">{p.name}</span>
                <span className="text-[13px] text-subtle-foreground">
                  <Facts
                    items={[
                      m.passkey_added({ site: p.site, date: formatWhen(p.createdAt) }),
                      p.lastUsedAt ? m.account_last_used({ date: formatWhen(p.lastUsedAt) }) : m.passkey_never_used(),
                    ]}
                  />
                </span>
              </div>
              <Button
                size="sm"
                variant="outline"
                disabled={remove.isPending && remove.variables.params.path.id === p.id}
                aria-label={m.common_action_for({ action: m.passkey_remove(), name: p.name })}
                onClick={() =>
                  confirming === p.id ? remove.mutate({ params: { path: { id: p.id } } }) : setConfirming(p.id)
                }
                onBlur={() => setConfirming(undefined)}
              >
                {confirming === p.id ? m.common_confirm_remove() : m.passkey_remove()}
              </Button>
            </li>
          ))}
        </ul>
      )}
      {remove.isError && (
        <p role="alert" className="text-destructive">
          {errorMessage(remove.error)}
        </p>
      )}
      {data.here && passkeysSupported() ? <AddPasskey site={data.here} /> : <NotHere />}
    </section>
  );
}

function AddPasskey({ site }: { site: string }) {
  const [name, setName] = useState(() => deviceName(navigator.userAgent));
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  // A passkey signs in without a code: with two-step verification on, adding one takes a code too.
  const { data: twoFactor } = useQuery(twoFactorQuery);
  const needsCode = twoFactor?.enabled === true;
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const queryClient = useQueryClient();
  const begin = $api.useMutation('post', '/auth/passkeys/begin');
  const finish = $api.useMutation('post', '/auth/passkeys/finish');

  const add = async () => {
    setError(undefined);
    setBusy(true);
    try {
      const { options, ceremony } = await begin.mutateAsync({ body: needsCode ? { password, code } : { password } });
      setPassword('');
      setCode('');
      const credential = await createPasskey(options);
      await finish.mutateAsync({ body: { ceremony, name: name.trim(), credential } });
      await invalidatePaths(queryClient, '/auth/passkeys');
    } catch (err) {
      setError(passkeyError(err) ?? errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        void add();
      }}
    >
      <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
        <TextField label={m.passkey_name()} className="flex-1" maxLength={40} value={name} onValueChange={setName} />
        {/* A passkey logs in for good: the password says it is the account's owner adding it. */}
        <TextField
          label={m.field_current_password()}
          className="flex-1"
          type="password"
          autoComplete="current-password"
          value={password}
          onValueChange={setPassword}
        />
        {needsCode && (
          <TextField
            label={m.code_app_label()}
            className="sm:w-32"
            autoComplete="one-time-code"
            maxLength={20}
            value={code}
            onValueChange={setCode}
          />
        )}
        <Button
          type="submit"
          className="h-11"
          disabled={busy || !name.trim() || !password || (needsCode && !code.trim())}
        >
          {busy ? m.passkey_waiting() : m.passkey_add()}
        </Button>
      </div>
      {error ? (
        <span role="alert" className="text-[12.5px] text-destructive">
          {error}
        </span>
      ) : (
        <span className="text-[12.5px] text-subtle-foreground">{m.passkey_add_where({ site })}</span>
      )}
    </form>
  );
}

/** A link to the account's 密碼與登入方式 page at another address. */
function accountLink(base: string) {
  return ({ children }: { children?: ReactNode }) => (
    <a href={`${base}/account/security`} className="text-foreground underline underline-offset-4">
      {children}
    </a>
  );
}

/** Where browsers refuse passkeys: say where they work instead. */
function NotHere() {
  const { data: status } = useQuery(statusQuery);
  const publicUrl = status?.publicUrl ?? '';
  const local =
    status?.origin === 'loopback' ? `http://localhost${window.location.port ? `:${window.location.port}` : ''}` : '';
  return (
    <p className="text-muted-foreground">
      {m.passkey_not_here()}
      {local && (
        <ParaglideMessage message={m.passkey_try_local} inputs={{ url: local }} markup={{ link: accountLink(local) }} />
      )}
      {publicUrl ? (
        <ParaglideMessage
          message={m.passkey_try_public}
          inputs={{ url: publicUrl }}
          markup={{ link: accountLink(publicUrl) }}
        />
      ) : (
        m.passkey_set_public()
      )}
    </p>
  );
}
