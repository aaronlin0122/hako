import { useQueryClient } from '@tanstack/react-query';
import { cn } from 'cn';
import { useRouter } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, errorMessage, type User } from '@/api/client';
import { meQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { pageTitle, sectionTitle } from '@/components/ui/headings';
import { Pills } from '@/components/ui/pills';
import { TextField } from '@/components/ui/text-field';
import { displayNameSchema, firstError } from '@/features/auth/schemas';
import { seesR18 } from '@/features/auth/guard';
import { setThemeChoice, themeChoice, type ThemeChoice } from '@/lib/theme';
import { m } from '@/paraglide/messages';
import { AccountMenu } from './AccountLayout';

/** Where the account opens: the name others see and how hako looks; on a phone, also the way to the other pages. */
export function ProfilePage({ user }: { user: User }) {
  return (
    <div className="flex max-w-2xl flex-col gap-10">
      <AccountMenu user={user} />
      <h1 className={cn(pageTitle, '-mb-4 max-lg:hidden')}>{m.account_tab_profile()}</h1>
      <DisplayName current={user.displayName} />
      <Theme />
      {seesR18(user) && <BlurR18 blur={user.blurR18} />}
    </div>
  );
}

function DisplayName({ current }: { current: string }) {
  const [name, setName] = useState(current);
  const [invalid, setInvalid] = useState<string>();
  const queryClient = useQueryClient();
  const router = useRouter();
  // The user comes from the route context: refetch it, then load the routes again.
  const save = $api.useMutation('put', '/auth/display-name', {
    onSuccess: async () => {
      await queryClient.refetchQueries({ queryKey: meQuery.queryKey });
      await router.invalidate();
    },
  });
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.field_display_name()}</h2>
        <p className="text-subtle-foreground">{m.account_name_intro()}</p>
      </div>
      <form
        noValidate
        className="flex flex-wrap items-start gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          const checked = displayNameSchema.safeParse(name);
          if (!checked.success) {
            setInvalid(firstError(checked.error.issues));
            return;
          }
          setInvalid(undefined);
          save.mutate({ body: { displayName: checked.data } });
        }}
      >
        <TextField
          label={m.field_display_name()}
          hideLabel
          className="min-w-0 flex-[1_1_240px]"
          value={name}
          onValueChange={(v) => {
            setName(v);
            if (!save.isPending) save.reset();
          }}
          error={invalid ?? (save.isError ? errorMessage(save.error) : undefined)}
        />
        <Button type="submit" disabled={save.isPending || name.trim() === current}>
          {m.common_save()}
        </Button>
        {save.isSuccess && <span className="self-center text-muted-foreground">{m.account_name_done()}</span>}
      </form>
    </section>
  );
}

/** Light or dark on this device; the accent is the admin's choice. */
function Theme() {
  const [choice, setChoice] = useState(themeChoice);
  const options: { value: ThemeChoice; label: string }[] = [
    { value: 'system', label: m.account_theme_system() },
    { value: 'light', label: m.account_theme_light() },
    { value: 'dark', label: m.account_theme_dark() },
  ];
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.account_theme()}</h2>
        <p className="text-subtle-foreground">{m.account_theme_intro()}</p>
      </div>
      <Pills
        label={m.account_theme()}
        options={options}
        value={choice}
        onChange={(c) => {
          setChoice(c);
          setThemeChoice(c);
        }}
      />
    </section>
  );
}

/** Whether covers of what is marked R18 show blurred until pointed at or tapped. */
function BlurR18({ blur }: { blur: boolean }) {
  const queryClient = useQueryClient();
  const router = useRouter();
  const save = $api.useMutation('put', '/auth/blur-r18', {
    onSuccess: async () => {
      await queryClient.refetchQueries({ queryKey: meQuery.queryKey });
      await router.invalidate();
    },
  });
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.account_r18()}</h2>
        <p className="text-subtle-foreground">{m.account_r18_intro()}</p>
      </div>
      <Pills
        label={m.account_r18()}
        options={[
          { value: 'blur', label: m.account_r18_blur() },
          { value: 'clear', label: m.account_r18_clear() },
        ]}
        value={(save.isPending ? save.variables.body.blur : blur) ? 'blur' : 'clear'}
        onChange={(v) => save.mutate({ body: { blur: v === 'blur' } })}
      />
      {save.error && <p className="text-[13px] text-destructive">{errorMessage(save.error)}</p>}
    </section>
  );
}
