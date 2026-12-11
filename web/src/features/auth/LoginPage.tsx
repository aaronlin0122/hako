import { useForm } from '@tanstack/react-form';
import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { z } from 'zod';
import { $api, errorMessage, errorStatus, type User } from '@/api/client';
import { meQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { AuthFootnote, AuthLayout } from './AuthLayout';
import { CodeStep } from './CodeStep';
import { PasskeyLogin } from './PasskeyLogin';
import { firstError, safeRedirect } from './schemas';

const loginSchema = z.object({
  username: z.string().trim().min(1, '請填帳號'),
  password: z.string().min(1, '請填密碼'),
});

export function LoginPage({ redirect }: { redirect?: string | undefined }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [submitError, setSubmitError] = useState<string>();
  const [locked, setLocked] = useState<string>();
  const [challenge, setChallenge] = useState<string>();
  const login = $api.useMutation('post', '/auth/login');
  const loggedIn = async (user: User) => {
    queryClient.setQueryData(meQuery.queryKey, user);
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
      <AuthLayout title="暫時鎖住了" intro={`${locked}。為了防止有人猜密碼，錯越多次要等越久。`}>
        <Button
          variant="outline"
          className="self-start"
          onClick={() => {
            setLocked(undefined);
            setSubmitError(undefined);
          }}
        >
          回到登入
        </Button>
        <AuthFootnote>
          <span>忘記密碼的話，請管理員給你一個重設連結。</span>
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
      />
    );
  }

  return (
    <AuthLayout title="登入">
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
            <Field
              label="帳號"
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
            <Field
              label="密碼"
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
          <p role="alert" className="text-accent">
            {submitError}
          </p>
        )}
        <form.Subscribe selector={(s) => s.isSubmitting}>
          {(submitting) => (
            <Button type="submit" disabled={submitting} className="h-11">
              {submitting ? '登入中…' : '登入'}
            </Button>
          )}
        </form.Subscribe>
      </form>
      <PasskeyLogin onLoggedIn={(user) => void loggedIn(user)} />
      <AuthFootnote>
        <span>還沒有帳號？hako 只能用邀請加入，請跟管理員要邀請連結。</span>
        <span>忘記密碼？請管理員給你一個重設連結。</span>
      </AuthFootnote>
    </AuthLayout>
  );
}
