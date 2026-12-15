import { useForm } from '@tanstack/react-form';
import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { z } from 'zod';
import { $api, errorMessage, errorStatus, type User } from '@/api/client';
import { loggedInAs } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { AuthFootnote, AuthLayout } from './AuthLayout';
import { CodeStep } from './CodeStep';
import { PasskeyLogin } from './PasskeyLogin';
import { safeRedirect } from './redirect';
import { firstError } from './schemas';
import { m } from '@/paraglide/messages';

const loginSchema = z.object({
  username: z.string().trim().min(1, m.login_username_required()),
  password: z.string().min(1, m.login_password_required()),
});

export function LoginPage({ redirect }: { redirect?: string | undefined }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [submitError, setSubmitError] = useState<string>();
  const [locked, setLocked] = useState<string>();
  const [challenge, setChallenge] = useState<string>();
  const login = $api.useMutation('post', '/auth/login');
  const loggedIn = async (user: User) => {
    loggedInAs(queryClient, user);
    await navigate({ href: safeRedirect(redirect) });
  };

  const form = useForm({
    defaultValues: { username: '', password: '' },
    validators: { onSubmit: loginSchema },
    onSubmit: async ({ value }) => {
      setSubmitError(undefined);
      try {
        const res = await login.mutateAsync({ body: value });
        if (res.user) await loggedIn(res.user);
        else if (res.challenge) setChallenge(res.challenge);
      } catch (err) {
        if (errorStatus(err) === 429) setLocked(errorMessage(err));
        else setSubmitError(errorMessage(err));
      }
    },
  });

  if (locked) {
    return (
      <AuthLayout title={m.login_locked_title()} intro={m.login_locked_intro({ reason: locked })}>
        <Button
          variant="outline"
          className="self-start"
          onClick={() => {
            setLocked(undefined);
            setSubmitError(undefined);
          }}
        >
          {m.auth_back_to_login()}
        </Button>
        <AuthFootnote>
          <span>{m.login_forgot_short()}</span>
        </AuthFootnote>
      </AuthLayout>
    );
  }

  if (challenge) {
    return (
      <CodeStep
        challenge={challenge}
        onLoggedIn={(user) => void loggedIn(user)}
        onExpired={(message) => {
          setChallenge(undefined);
          setSubmitError(message);
        }}
        onLocked={(message) => {
          setChallenge(undefined);
          setLocked(message);
        }}
        onBack={() => setChallenge(undefined)}
      />
    );
  }

  return (
    <AuthLayout title={m.login_title()}>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          void form.handleSubmit();
        }}
      >
        <form.Field name="username">
          {(field) => (
            <TextField
              label={m.field_username()}
              autoComplete="username"
              autoFocus
              value={field.state.value}
              onValueChange={field.handleChange}
              onBlur={field.handleBlur}
              error={firstError(field.state.meta.errors)}
            />
          )}
        </form.Field>
        <form.Field name="password">
          {(field) => (
            <TextField
              label={m.field_password()}
              type="password"
              autoComplete="current-password"
              value={field.state.value}
              onValueChange={field.handleChange}
              onBlur={field.handleBlur}
              error={firstError(field.state.meta.errors)}
            />
          )}
        </form.Field>
        {submitError && (
          <p role="alert" className="text-destructive">
            {submitError}
          </p>
        )}
        <form.Subscribe selector={(s) => s.isSubmitting}>
          {(submitting) => (
            <Button type="submit" disabled={submitting} className="h-11">
              {submitting ? m.login_submitting() : m.login_submit()}
            </Button>
          )}
        </form.Subscribe>
      </form>
      <PasskeyLogin onLoggedIn={(user) => void loggedIn(user)} />
      <AuthFootnote>
        <span>{m.login_no_account()}</span>
        <span>{m.login_forgot()}</span>
      </AuthFootnote>
    </AuthLayout>
  );
}
