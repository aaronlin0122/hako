import { useForm } from '@tanstack/react-form';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { z } from 'zod';
import { $api, errorMessage, type Permissions } from '@/api/client';
import { meQuery } from '@/api/queries';
import { Button, buttonVariants } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { formatBytes, formatDate } from '@/lib/format';
import { AuthFootnote, AuthLayout } from './AuthLayout';
import { permissionParts } from './permissions';
import { PasswordStrength } from './PasswordStrength';
import { displayNameSchema, firstError, passwordSchema, usernameSchema } from './schemas';
import { m } from '@/paraglide/messages';

const acceptSchema = z.object({
  displayName: displayNameSchema,
  username: usernameSchema,
  password: passwordSchema,
});

function describePermissions(p: Permissions): string {
  const what = permissionParts(p).join(m.list_separator()) || m.invite_what_nothing();
  let upload = '';
  if (p.canUpload) {
    upload =
      p.uploadQuotaBytes > 0 ? m.invite_upload_quota({ quota: formatBytes(p.uploadQuotaBytes) }) : m.invite_upload();
  }
  return m.invite_permissions({ what, upload });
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

  if (invite.isPending) return <AuthLayout title={m.invite_loading()}>{null}</AuthLayout>;
  if (invite.isError) {
    return (
      <AuthLayout title={m.link_unusable()} intro={m.invite_unusable_intro()}>
        <Link to="/login" className={buttonVariants({ variant: 'outline', className: 'self-start' })}>
          {m.auth_back_to_login()}
        </Link>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      title={m.invite_title({ name: invite.data.invitedBy })}
      intro={describePermissions(invite.data.permissions)}
    >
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
            <TextField
              label={m.field_display_name()}
              hint={m.field_display_name_hint()}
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
            <TextField
              label={m.field_username()}
              hint={m.field_username_hint()}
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
            <TextField
              label={m.field_password()}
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
          <p role="alert" className="text-destructive">
            {submitError}
          </p>
        )}
        <form.Subscribe selector={(s) => s.isSubmitting}>
          {(submitting) => (
            <Button type="submit" disabled={submitting} className="h-11">
              {submitting ? m.common_creating() : m.invite_create()}
            </Button>
          )}
        </form.Subscribe>
      </form>
      <AuthFootnote>
        <span>{m.invite_once({ date: formatDate(invite.data.expiresAt) })}</span>
      </AuthFootnote>
    </AuthLayout>
  );
}
