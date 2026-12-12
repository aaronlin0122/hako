import { Facts } from '@/components/ui/facts';
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useTitle } from '@/components/ui/use-title';
import { useNavigate, useRouter } from '@tanstack/react-router';
import { LogOut } from 'lucide-react';
import { Card } from '@/components/ui/card';
import { useState } from 'react';
import { $api, api, errorMessage, type User } from '@/api/client';
import { invalidatePaths, meQuery } from '@/api/queries';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { PasswordStrength } from '@/features/auth/PasswordStrength';
import { displayNameSchema, firstError, passwordSchema } from '@/features/auth/schemas';
import { formatWhen } from '@/lib/format';
import { deviceName } from './device';
import { Pills } from '@/components/ui/pills';
import { setThemeChoice, themeChoice, type ThemeChoice } from '@/lib/theme';
import { PasskeySection } from './PasskeySection';
import { TwoFactorSection } from './TwoFactorSection';
import { m } from '@/paraglide/messages';
import { devicesQuery } from './queries';
import { forgetRecentHits } from '@/features/search/recent';
import { canWatchAnime } from '@/features/auth/guard';
import { WatchHistory } from '@/features/anime/WatchHistory';

/** The viewer's own account: what they watched lately, name, devices, password, passkeys and two-step verification. */
export function AccountPage({ user }: { user: User }) {
  useTitle(m.nav_account());
  return (
    <main id="main" className="mx-auto flex max-w-[720px] flex-col gap-12 px-5 pt-6 pb-24 md:pt-8">
      <div className="flex items-start gap-4">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <h1 className="text-[28px] font-bold tracking-tight">{m.account_title()}</h1>
          <p className="wrap-break-word text-muted-foreground">
            {m.account_who({ name: user.displayName, username: user.username })}
          </p>
        </div>
        <LogoutButton />
      </div>
      {canWatchAnime(user) && <WatchHistory />}
      <DisplayName current={user.displayName} />
      <Theme />
      <Devices />
      <ChangePassword />
      <PasskeySection />
      <TwoFactorSection />
    </main>
  );
}

/** Signs this device out. */
function LogoutButton() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  return (
    <Button
      variant="outline"
      disabled={busy}
      onClick={async () => {
        setBusy(true);
        await api.POST('/auth/logout');
        queryClient.clear();
        forgetRecentHits();
        await navigate({ to: '/login' });
      }}
    >
      <LogOut />
      {m.nav_logout()}
    </Button>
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
        <h2 className="text-xl font-semibold">{m.account_theme()}</h2>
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

const shownDevices = 5;

function Devices() {
  const { data: devices } = useSuspenseQuery(devicesQuery);
  const [all, setAll] = useState(false);
  const queryClient = useQueryClient();
  const onSettled = () => invalidatePaths(queryClient, '/auth/sessions');
  const end = $api.useMutation('delete', '/auth/sessions/{id}', { onSettled });
  const endOthers = $api.useMutation('delete', '/auth/sessions', { onSettled });
  const others = devices.length - 1;
  const error = end.error ?? endOthers.error;
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="flex grow basis-64 flex-col gap-1">
          <h2 className="text-xl font-semibold">{m.account_devices()}</h2>
          <p className="text-subtle-foreground">{m.account_devices_intro()}</p>
        </div>
        {others > 0 && (
          <Button variant="outline" size="sm" disabled={endOthers.isPending} onClick={() => endOthers.mutate({})}>
            {m.account_end_others({ count: others })}
          </Button>
        )}
      </div>
      <Card render={<ul />} variant="list">
        {(all ? devices : devices.slice(0, shownDevices)).map((d) => (
          <li key={d.id} className="flex items-center gap-4 px-4 py-3">
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="font-medium">
                {deviceName(d.userAgent)}
                {d.current && (
                  <Badge variant="soft" className="ml-2 text-xs font-normal">
                    {m.account_this_device()}
                  </Badge>
                )}
              </span>
              <span className="text-[13px] text-subtle-foreground">
                <Facts
                  items={[
                    d.ip,
                    m.account_last_used({ date: formatWhen(d.lastSeenAt) }),
                    m.account_signed_in({ date: formatWhen(d.createdAt) }),
                  ]}
                />
              </span>
            </div>
            {!d.current && (
              <Button
                size="sm"
                variant="outline"
                disabled={end.isPending && end.variables.params.path.id === d.id}
                onClick={() => end.mutate({ params: { path: { id: d.id } } })}
              >
                {m.nav_logout()}
              </Button>
            )}
          </li>
        ))}
        {devices.length > shownDevices && (
          <li>
            <Button variant="ghost" onClick={() => setAll(!all)} className="h-12 w-full rounded-none">
              {all ? m.common_show_less() : m.account_devices_all({ count: devices.length })}
            </Button>
          </li>
        )}
      </Card>
      {error && (
        <p role="alert" className="text-destructive">
          {errorMessage(error)}
        </p>
      )}
    </section>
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
        <h2 className="text-xl font-semibold">{m.field_display_name()}</h2>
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
            save.reset();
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

function ChangePassword() {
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
        <h2 className="text-xl font-semibold">{m.account_password()}</h2>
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
        <TextField
          label={m.field_current_password()}
          type="password"
          autoComplete="current-password"
          value={current}
          onValueChange={(v) => {
            setCurrent(v);
            change.reset();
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
            change.reset();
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
