import { useQuery, useQueryClient } from '@tanstack/react-query';
import { cn } from 'cn';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths, meQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { pageTitle, sectionTitle } from '@/components/ui/headings';
import { TextField } from '@/components/ui/text-field';
import { PasswordStrength } from '@/features/auth/PasswordStrength';
import { firstError, passwordSchema } from '@/features/auth/schemas';
import { m } from '@/paraglide/messages';
import { PasskeySection } from './PasskeySection';
import { TwoFactorSection } from './TwoFactorSection';

/** How the viewer logs in: their password, passkeys and two-step verification. */
export function SecurityPage() {
  return (
    <div className="flex max-w-2xl flex-col gap-10">
      <h1 className={cn(pageTitle, '-mb-4')}>{m.account_tab_security()}</h1>
      <ChangePassword />
      <PasskeySection />
      <TwoFactorSection />
    </div>
  );
}

function ChangePassword() {
  // The account name, unseen, tells a password manager whose password changes.
  const { data: me } = useQuery(meQuery);
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [invalid, setInvalid] = useState<string>();
  const queryClient = useQueryClient();
  const change = $api.useMutation('put', '/auth/password', {
    onSuccess: () => {
      setCurrent('');
      setNext('');
      void invalidatePaths(queryClient, '/auth/sessions');
    },
  });
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.account_password()}</h2>
        <p className="text-subtle-foreground">{m.account_password_intro()}</p>
      </div>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          const checked = passwordSchema.safeParse(next);
          if (!checked.success) {
            setInvalid(firstError(checked.error.issues));
            return;
          }
          setInvalid(undefined);
          change.mutate({ body: { current, next } });
        }}
      >
        <input type="text" autoComplete="username" value={me?.username ?? ''} readOnly hidden />
        <TextField
          label={m.field_current_password()}
          type="password"
          autoComplete="current-password"
          value={current}
          onValueChange={(v) => {
            setCurrent(v);
            if (!change.isPending) change.reset();
          }}
          error={change.isError ? errorMessage(change.error) : undefined}
        />
        <TextField
          label={m.field_new_password()}
          type="password"
          autoComplete="new-password"
          value={next}
          onValueChange={(v) => {
            setNext(v);
            if (!change.isPending) change.reset();
          }}
          error={invalid}
          hint={<PasswordStrength password={next} />}
        />
        <div className="flex items-center gap-4">
          <Button type="submit" disabled={change.isPending || !current || !next}>
            {change.isPending ? m.account_password_saving() : m.account_password_save()}
          </Button>
          {change.isSuccess && <span className="text-muted-foreground">{m.account_password_done()}</span>}
        </div>
      </form>
    </section>
  );
}
