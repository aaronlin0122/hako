import { useState } from 'react';
import { $api, errorMessage, errorStatus, type User } from '@/api/client';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { AuthFootnote, AuthLayout } from './AuthLayout';
import { m } from '@/paraglide/messages';

type CodeStepProps = {
  challenge: string;
  onLoggedIn: (user: User) => void;
  /** The challenge ran out: back to the password, with why. */
  onExpired: (message: string) => void;
  onLocked: (message: string) => void;
  /** Back to the password, to log in as someone else or with a passkey. */
  onBack: () => void;
};

/** The six digits of an app code; a pasted "123 456" keeps all six. */
const appDigits = (v: string) => v.replace(/\D/g, '').slice(0, 6);

/** The second login step: a code from the authenticator app, or a recovery code. */
export function CodeStep({ challenge, onLoggedIn, onExpired, onLocked, onBack }: CodeStepProps) {
  const [code, setCode] = useState('');
  const [recovery, setRecovery] = useState(false);
  const submit = $api.useMutation('post', '/auth/login/code', {
    onSuccess: onLoggedIn,
    onError: (err) => {
      setCode('');
      if (errorStatus(err) === 410) onExpired(errorMessage(err));
      if (errorStatus(err) === 429) onLocked(errorMessage(err));
    },
  });
  const ready = recovery ? code.trim().length >= 10 : code.length === 6;

  return (
    <AuthLayout title={m.code_title()} intro={recovery ? m.code_intro_recovery() : m.code_intro_app()}>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          submit.mutate({ body: { challenge, code: code.trim() } });
        }}
      >
        <TextField
          key={recovery ? 'recovery' : 'code'}
          label={recovery ? m.code_recovery_label() : m.code_app_label()}
          autoFocus
          mono={recovery}
          inputMode={recovery ? 'text' : 'numeric'}
          autoComplete={recovery ? 'off' : 'one-time-code'}
          maxLength={20}
          value={code}
          onValueChange={(v) => {
            setCode(recovery ? v : appDigits(v));
            submit.reset();
          }}
          error={submit.isError ? errorMessage(submit.error) : undefined}
        />
        <Button type="submit" disabled={!ready || submit.isPending} className="h-11">
          {submit.isPending ? m.code_checking() : m.login_submit()}
        </Button>
      </form>
      <AuthFootnote>
        <Button
          variant="link"
          className="h-auto self-start p-0 text-left text-foreground underline"
          onClick={() => {
            setRecovery(!recovery);
            setCode('');
            submit.reset();
          }}
        >
          {recovery ? m.code_use_app() : m.code_use_recovery()}
        </Button>
        <Button variant="link" className="h-auto self-start p-0 text-left text-foreground underline" onClick={onBack}>
          {m.auth_back_to_login()}
        </Button>
      </AuthFootnote>
    </AuthLayout>
  );
}
