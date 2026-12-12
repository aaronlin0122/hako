import { useState } from 'react';
import { $api, errorMessage, type User } from '@/api/client';
import { Button } from '@/components/ui/button';
import { passkeyError, passkeysSupported, signInWithPasskey } from '@/lib/passkey';
import { m } from '@/paraglide/messages';

/** Log in with a passkey instead of the password; hidden where browsers refuse them. */
export function PasskeyLogin({ onLoggedIn }: { onLoggedIn: (user: User) => void }) {
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const begin = $api.useMutation('post', '/auth/passkey-login/begin');
  const finish = $api.useMutation('post', '/auth/passkey-login/finish');
  if (!passkeysSupported() || isAddress(window.location.hostname)) return null;

  const login = async () => {
    setError(undefined);
    setBusy(true);
    try {
      const { options, ceremony } = await begin.mutateAsync({});
      const credential = await signInWithPasskey(options);
      onLoggedIn(await finish.mutateAsync({ body: { ceremony, credential } }));
    } catch (err) {
      setError(passkeyError(err) ?? errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-2">
      <Button variant="outline" className="h-11" disabled={busy} onClick={() => void login()}>
        {busy ? m.passkey_waiting() : m.passkey_login()}
      </Button>
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

/** Whether a host name is a bare IP address, where passkeys never work. */
const isAddress = (host: string) => /^[\d.]+$/.test(host) || host.includes(':') || host.startsWith('[');
