import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { loggedInAs } from '@/api/queries';
import { Button, buttonVariants } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { AuthLayout } from './AuthLayout';
import { PasswordStrength } from './PasswordStrength';
import { firstError, passwordSchema } from './schemas';
import { m } from '@/paraglide/messages';

/** Set a new password through the one-time link the admin made. */
export function ResetPage({ token }: { token: string }) {
  const reset = $api.useQuery('get', '/password-resets/{token}', { params: { path: { token } } });
  const [password, setPassword] = useState('');
  const [invalid, setInvalid] = useState<string>();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const submit = $api.useMutation('post', '/password-resets/{token}', {
    onSuccess: async ({ user }) => {
      // An account with two-factor logs in as usual, with its code.
      if (!user) return;
      loggedInAs(queryClient, user);
      await navigate({ to: '/' });
    },
  });

  if (reset.isPending) return <AuthLayout title={m.common_loading()}>{null}</AuthLayout>;
  if (submit.isSuccess && !submit.data.user) {
    return (
      <AuthLayout title={m.reset_done_title()} intro={m.reset_done_code_intro()}>
        <Link to="/login" className={buttonVariants({ className: 'self-start' })}>
          {m.auth_back_to_login()}
        </Link>
      </AuthLayout>
    );
  }
  if (reset.isError) {
    return (
      <AuthLayout title={m.link_unusable()} intro={m.reset_unusable_intro()}>
        <Link to="/login" className={buttonVariants({ variant: 'outline', className: 'self-start' })}>
          {m.auth_back_to_login()}
        </Link>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      title={m.reset_title()}
      intro={m.reset_intro({ username: reset.data.username, name: reset.data.displayName })}
    >
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          const checked = passwordSchema.safeParse(password);
          if (!checked.success) {
            setInvalid(firstError(checked.error.issues));
            return;
          }
          setInvalid(undefined);
          submit.mutate({ params: { path: { token } }, body: { password } });
        }}
      >
        <input type="text" autoComplete="username" value={reset.data.username} readOnly hidden />
        <TextField
          label={m.field_new_password()}
          type="password"
          autoComplete="new-password"
          autoFocus
          value={password}
          onValueChange={setPassword}
          error={invalid ?? (submit.isError ? errorMessage(submit.error) : undefined)}
          hint={<PasswordStrength password={password} />}
        />
        <Button type="submit" disabled={submit.isPending} className="h-11">
          {submit.isPending ? m.common_setting() : m.reset_submit()}
        </Button>
      </form>
    </AuthLayout>
  );
}
