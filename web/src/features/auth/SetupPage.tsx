import { useForm } from '@tanstack/react-form';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { Check } from 'lucide-react';
import { useState } from 'react';
import { z } from 'zod';
import { $api, errorMessage } from '@/api/client';
import { loggedInAs, statusQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { AuthFootnote, AuthLayout } from './AuthLayout';
import { PasswordStrength } from './PasswordStrength';
import { displayNameSchema, firstError, passwordSchema, usernameSchema } from './schemas';
import { m } from '@/paraglide/messages';

const setupSchema = z.object({
  username: usernameSchema,
  displayName: displayNameSchema,
  password: passwordSchema,
  libraryRoot: z.string().trim().min(1, m.setup_library_required()),
});

/** First run: create the admin and choose the library root. */
export function SetupPage({ allowedHere }: { allowedHere: boolean }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [submitError, setSubmitError] = useState<string>();
  const setup = $api.useMutation('post', '/setup');
  const { data: status } = useQuery(statusQuery);

  const form = useForm({
    // The route has loaded the status, so its suggestion is here at once.
    defaultValues: { username: '', displayName: '', password: '', libraryRoot: status?.suggestedRoot || 'D:\\Library' },
    validators: { onSubmit: setupSchema },
    onSubmit: async ({ value }) => {
      setSubmitError(undefined);
      try {
        const user = await setup.mutateAsync({ body: value });
        loggedInAs(queryClient, user);
        queryClient.setQueryData(statusQuery.queryKey, (s) => s && { ...s, setupRequired: false });
        await navigate({ to: '/' });
      } catch (err) {
        setSubmitError(errorMessage(err));
      }
    },
  });

  if (!allowedHere) {
    return (
      <AuthLayout title={m.setup_not_here_title()} intro={m.setup_not_here_intro()}>
        <AuthFootnote>
          <span>{m.setup_open_local({ url: 'http://localhost:8080' })}</span>
        </AuthFootnote>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      title={m.setup_title()}
      intro={m.setup_intro()}
      notice={
        // A release build was just installed: hako.exe opens this page last.
        status?.version.startsWith('v') && (
          <p className="flex items-center gap-2 rounded-lg bg-muted px-3 py-2 text-[13px] text-success">
            <Check size={15} aria-hidden />
            {m.setup_installed({ version: status.version })}
          </p>
        )
      }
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
              label={m.setup_name()}
              hint={m.setup_name_hint()}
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
              label={m.setup_username()}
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
        <form.Field name="libraryRoot">
          {(field) => (
            <TextField
              label={m.setup_library()}
              hint={m.setup_library_hint()}
              mono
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
              {submitting ? m.common_setting() : m.setup_submit()}
            </Button>
          )}
        </form.Subscribe>
      </form>
    </AuthLayout>
  );
}
