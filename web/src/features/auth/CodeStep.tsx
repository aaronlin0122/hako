import { useState } from 'react';
import { $api, errorMessage, errorStatus, type User } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { AuthFootnote, AuthLayout } from './AuthLayout';

type CodeStepProps = {
  challenge: string;
  onLoggedIn: (user: User) => void;
  /** The challenge ran out: back to the password, with why. */
  onExpired: (message: string) => void;
  onLocked: (message: string) => void;
};

/** The second login step: a code from the authenticator app, or a recovery code. */
export function CodeStep({ challenge, onLoggedIn, onExpired, onLocked }: CodeStepProps) {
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
    <AuthLayout
      title="輸入驗證碼"
      intro={
        recovery ? '輸入一組你存下來的復原碼，每組只能用一次。' : '打開手機上的驗證器 App，輸入 hako 顯示的 6 位數字。'
      }
    >
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          submit.mutate({ body: { challenge, code: code.trim() } });
        }}
      >
        <Field
          key={recovery ? 'recovery' : 'code'}
          label={recovery ? '復原碼' : '驗證碼'}
          autoFocus
          mono={recovery}
          inputMode={recovery ? 'text' : 'numeric'}
          autoComplete={recovery ? 'off' : 'one-time-code'}
          maxLength={recovery ? 20 : 6}
          value={code}
          onValueChange={(v) => {
            setCode(recovery ? v : v.replace(/\D/g, ''));
            submit.reset();
          }}
          error={submit.isError ? errorMessage(submit.error) : undefined}
        />
        <Button type="submit" disabled={!ready || submit.isPending} className="h-11">
          {submit.isPending ? '確認中…' : '登入'}
        </Button>
      </form>
      <AuthFootnote>
        <button
          type="button"
          className="cursor-pointer self-start text-left underline underline-offset-4"
          onClick={() => {
            setRecovery(!recovery);
            setCode('');
            submit.reset();
          }}
        >
          {recovery ? '改用驗證器 App 的數字' : '手機不在身邊？改用復原碼'}
        </button>
      </AuthFootnote>
    </AuthLayout>
  );
}
