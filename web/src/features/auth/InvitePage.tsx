import { useForm } from '@tanstack/react-form';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { z } from 'zod';
import { $api, errorMessage, type Permissions } from '@/api/client';
import { meQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatBytes, formatDate } from '@/lib/format';
import { AuthFootnote, AuthLayout } from './AuthLayout';
import { PasswordStrength } from './PasswordStrength';
import { displayNameSchema, firstError, passwordSchema, usernameSchema } from './schemas';

const acceptSchema = z.object({
  displayName: displayNameSchema,
  username: usernameSchema,
  password: passwordSchema,
});

function describePermissions(p: Permissions): string {
  const can = ['下載資源'];
  if (p.canWatchAnime) can.unshift('看動漫');
  let text = `你可以${can.join('、')}`;
  if (p.canUpload) {
    const limit = p.uploadQuotaBytes > 0 ? `最多 ${formatBytes(p.uploadQuotaBytes)}，` : '';
    text += `，也可以上傳檔案（${limit}核准後才會公開）`;
  }
  return text + '。';
}

export function InvitePage({ token }: { token: string }) {
  const invite = $api.useQuery('get', '/invites/{token}', { params: { path: { token } } });
  const accept = $api.useMutation('post', '/invites/{token}/accept');
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [submitError, setSubmitError] = useState<string>();

  const form = useForm({
    defaultValues: { displayName: '', username: '', password: '' },
    validators: { onSubmit: acceptSchema },
    onSubmit: async ({ value }) => {
      setSubmitError(undefined);
      try {
        const user = await accept.mutateAsync({ params: { path: { token } }, body: value });
        queryClient.setQueryData(meQuery.queryKey, user);
        await navigate({ to: '/' });
      } catch (err) {
        setSubmitError(errorMessage(err));
      }
    },
  });

  if (invite.isPending) return <AuthLayout title="讀取邀請中…">{null}</AuthLayout>;
  if (invite.isError) {
    return (
      <AuthLayout
        title="這個連結不能用了"
        intro="邀請連結可能已經過期、被用過，或被管理員作廢。請跟邀請你的人要一個新的。"
      >
        <Link to="/login" className="self-start rounded-lg border border-line px-4 py-2.5 hover:bg-hover">
          回到登入
        </Link>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout title={`${invite.data.invitedBy} 邀請你加入`} intro={describePermissions(invite.data.permissions)}>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          void form.handleSubmit();
        }}
      >
        <form.Field name="displayName">
          {(field) => (
            <Field
              label="顯示名稱"
              hint="別人看到的名字，之後可以改。"
              autoFocus
              value={field.state.value}
              onValueChange={field.handleChange}
              onBlur={field.handleBlur}
              error={firstError(field.state.meta.errors)}
            />
          )}
        </form.Field>
        <form.Field name="username">
          {(field) => (
            <Field
              label="帳號"
              hint="登入用，英文字母、數字或底線。"
              autoComplete="username"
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
              autoComplete="new-password"
              value={field.state.value}
              onValueChange={field.handleChange}
              onBlur={field.handleBlur}
              error={firstError(field.state.meta.errors)}
              hint={<PasswordStrength password={field.state.value} />}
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
              {submitting ? '建立中…' : '建立帳號'}
            </Button>
          )}
        </form.Subscribe>
      </form>
      <AuthFootnote>
        <span>這個連結只能用一次，{formatDate(invite.data.expiresAt)}失效。</span>
      </AuthFootnote>
    </AuthLayout>
  );
}
