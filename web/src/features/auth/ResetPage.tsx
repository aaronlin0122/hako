import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { api, errorMessage, unwrap } from '@/api/client';
import { meQuery, passwordResetQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { AuthLayout } from './AuthLayout';
import { PasswordStrength } from './PasswordStrength';
import { firstError, passwordSchema } from './schemas';

/** Set a new password through the one-time link the admin made. */
export function ResetPage({ token }: { token: string }) {
  const reset = useQuery(passwordResetQuery(token));
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string>();
  const [pending, setPending] = useState(false);
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  if (reset.isPending) return <AuthLayout title="讀取中…">{null}</AuthLayout>;
  if (reset.isError) {
    return (
      <AuthLayout title="這個連結不能用了" intro="重設密碼連結可能已經過期或用過了。請跟管理員要一個新的。">
        <Link to="/login" className="self-start rounded-lg border border-line px-4 py-2.5 hover:bg-hover">
          回到登入
        </Link>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      title="設定新密碼"
      intro={`帳號 ${reset.data.username}（${reset.data.displayName}）。設好後，其他裝置都會登出。`}
    >
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          const checked = passwordSchema.safeParse(password);
          if (!checked.success) {
            setError(firstError(checked.error.issues));
            return;
          }
          setError(undefined);
          setPending(true);
          unwrap(api.POST('/password-resets/{token}', { params: { path: { token } }, body: { password } }))
            .then(async (user) => {
              queryClient.setQueryData(meQuery.queryKey, user);
              await navigate({ to: '/' });
            })
            .catch((err: unknown) => setError(errorMessage(err)))
            .finally(() => setPending(false));
        }}
      >
        <input type="text" autoComplete="username" value={reset.data.username} readOnly hidden />
        <Field
          label="新密碼"
          type="password"
          autoComplete="new-password"
          autoFocus
          value={password}
          onValueChange={setPassword}
          error={error}
          hint={<PasswordStrength password={password} />}
        />
        <Button type="submit" disabled={pending} className="h-11">
          {pending ? '設定中…' : '設定密碼並登入'}
        </Button>
      </form>
    </AuthLayout>
  );
}
