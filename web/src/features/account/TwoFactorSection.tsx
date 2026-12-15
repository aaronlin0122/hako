import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { copyLabel, useCopy } from '@/lib/clipboard';
import { useState } from 'react';
import { $api, errorMessage, isProblemCode } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { QrCode } from '@/components/ui/qr-code';
import { sectionTitle } from '@/components/ui/headings';
import { m } from '@/paraglide/messages';
import { passkeysQuery, twoFactorQuery } from './queries';

/** Two-step verification with an authenticator app, for the admin. */
export function TwoFactorSection() {
  const { data: st } = useSuspenseQuery(twoFactorQuery);
  // A passkey signs in without the code: with it on, each must be theirs.
  const passkeys = useQuery({ ...passkeysQuery, enabled: st.enabled }).data?.passkeys.length ?? 0;
  const [codes, setCodes] = useState<string[]>();
  const [asking, setAsking] = useState<PasswordAction>();
  // The new key, once the password has confirmed it is them.
  const [setup, setSetup] = useState<{ key: string; uri: string }>();
  // Why a setup ended without turning it on: too many wrong codes.
  const [lost, setLost] = useState<string>();
  const queryClient = useQueryClient();
  const refresh = () => invalidatePaths(queryClient, '/auth/two-factor');

  if (!st.available) return null;
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.twofactor_title()}</h2>
        <p className="text-subtle-foreground">
          {m.twofactor_intro()}
          <InfoTip>{m.twofactor_more()}</InfoTip>
        </p>
      </div>
      {codes ? (
        <RecoveryCodes codes={codes} onDone={() => setCodes(undefined)} />
      ) : st.enabled ? (
        <div className="flex flex-col gap-3">
          <p>
            <span className="font-medium text-success">{m.twofactor_on()}</span>
            <span className="text-muted-foreground">{m.twofactor_recovery_left({ count: st.recoveryLeft })}</span>
          </p>
          {passkeys > 0 && <p className="text-muted-foreground">{m.twofactor_passkeys_skip({ count: passkeys })}</p>}
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => setAsking('recovery')}>
              {m.twofactor_renew()}
            </Button>
            <Button variant="outline" onClick={() => setAsking('disable')}>
              {m.twofactor_disable()}
            </Button>
          </div>
        </div>
      ) : setup ? (
        <Setup
          setup={setup}
          onEnabled={(c) => {
            setSetup(undefined);
            setCodes(c);
            // Asked again at once, not when the codes are put away: adding
            // a passkey meanwhile asks for a code from now on.
            void refresh();
          }}
          onLost={(why) => {
            setSetup(undefined);
            setLost(why);
          }}
        />
      ) : (
        <div className="flex flex-col items-start gap-2">
          <Button onClick={() => setAsking('enable')}>{m.twofactor_enable()}</Button>
          {lost && (
            <p role="alert" className="text-destructive">
              {lost}
            </p>
          )}
        </div>
      )}
      <PasswordDialog
        open={asking !== undefined}
        action={asking}
        onClose={() => setAsking(undefined)}
        onCodes={(c) => {
          setAsking(undefined);
          setCodes(c);
          void refresh();
        }}
        onSetup={(s) => {
          setAsking(undefined);
          setLost(undefined);
          setSetup(s);
        }}
        onDisabled={() => {
          setAsking(undefined);
          void refresh();
        }}
      />
    </section>
  );
}

type SetupProps = {
  setup: { key: string; uri: string };
  onEnabled: (codes: string[]) => void;
  /** The key was dropped, after too many wrong codes: setup starts again. */
  onLost: (why: string) => void;
};

/** Show the key as a QR code, then confirm one code from the app. */
function Setup({ setup, onEnabled, onLost }: SetupProps) {
  const [code, setCode] = useState('');
  const enable = $api.useMutation('post', '/auth/two-factor/enable', {
    onSuccess: (r) => onEnabled(r.codes),
    onError: (err) => {
      if (isProblemCode(err, 'two_factor_not_set_up')) onLost(errorMessage(err));
    },
  });

  return (
    <div className="flex flex-col gap-5 rounded-lg border border-border p-5">
      <div className="flex flex-wrap items-start gap-6">
        <QrCode text={setup.uri} label={m.twofactor_qr_label()} />
        <ol className="flex min-w-[240px] flex-1 list-decimal flex-col gap-2 pl-5 text-muted-foreground">
          <li>{m.twofactor_step_open()}</li>
          <li>
            {m.twofactor_step_scan()}
            <code className="mt-1.5 block font-mono text-[13px] break-all text-foreground select-all">{setup.key}</code>
          </li>
          <li>{m.twofactor_step_code()}</li>
        </ol>
      </div>
      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          enable.mutate({ body: { code: code.trim() } });
        }}
      >
        <TextField
          label={m.code_app_label()}
          inputMode="numeric"
          autoComplete="one-time-code"
          className="w-40"
          maxLength={20}
          value={code}
          onValueChange={(v) => {
            // A pasted "123 456" keeps all six digits.
            setCode(v.replace(/\D/g, '').slice(0, 6));
            enable.reset();
          }}
          error={enable.isError ? errorMessage(enable.error) : undefined}
        />
        <Button type="submit" className="h-11" disabled={code.length !== 6 || enable.isPending}>
          {enable.isPending ? m.code_checking() : m.twofactor_confirm()}
        </Button>
      </form>
    </div>
  );
}

/** The recovery codes, shown once right after they are made. */
function RecoveryCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const copied = useCopy();
  const text = codes.join('\n');
  const download = () => {
    const url = URL.createObjectURL(new Blob([`${m.twofactor_codes_file()}\n\n${text}\n`], { type: 'text/plain' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = m.twofactor_codes_filename();
    a.click();
    // Safari starts the download after the click returns: revoked at once,
    // the file is gone before it is saved.
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
  };
  return (
    <div className="flex flex-col gap-4 rounded-lg border border-border p-5">
      <div className="flex flex-col gap-1">
        <span className="font-semibold">{m.twofactor_codes_title()}</span>
        <span className="text-muted-foreground">{m.twofactor_codes_intro()}</span>
      </div>
      <ul className="grid grid-cols-2 gap-x-8 gap-y-1.5 font-mono text-[15px] sm:grid-cols-[repeat(2,max-content)]">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" onClick={download}>
          {m.twofactor_codes_download()}
        </Button>
        <Button variant="outline" onClick={() => copied.copy(text)}>
          {copyLabel(copied.state, m.common_copy())}
        </Button>
        <Button onClick={onDone}>{m.twofactor_codes_done()}</Button>
      </div>
    </div>
  );
}

type PasswordAction = 'enable' | 'disable' | 'recovery';

type PasswordDialogProps = {
  open: boolean;
  action: PasswordAction | undefined;
  onClose: () => void;
  onCodes: (codes: string[]) => void;
  onDisabled: () => void;
  onSetup: (setup: { key: string; uri: string }) => void;
};

const dialogText: Record<PasswordAction, { title: () => string; note: () => string; confirm: () => string }> = {
  enable: { title: m.twofactor_enable, note: m.twofactor_enable_note, confirm: m.twofactor_enable_confirm },
  disable: { title: m.twofactor_disable, note: m.twofactor_disable_note, confirm: m.twofactor_disable_confirm },
  recovery: { title: m.twofactor_renew, note: m.twofactor_renew_note, confirm: m.twofactor_renew_confirm },
};

/**
 * Ask for the password before turning it on or off, or replacing the recovery codes; for the two
 * that could take the second step away, a code too.
 */
function PasswordDialog({ open, action, onClose, onCodes, onDisabled, onSetup }: PasswordDialogProps) {
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const needsCode = action === 'disable' || action === 'recovery';
  const begin = $api.useMutation('post', '/auth/two-factor/setup', { onSuccess: onSetup });
  const disable = $api.useMutation('post', '/auth/two-factor/disable', { onSuccess: onDisabled });
  const renew = $api.useMutation('post', '/auth/two-factor/recovery-codes', { onSuccess: (r) => onCodes(r.codes) });
  const mutation = { enable: begin, disable, recovery: renew }[action ?? 'recovery'];
  const text = dialogText[action ?? 'recovery'];
  const close = () => {
    setPassword('');
    setCode('');
    begin.reset();
    disable.reset();
    renew.reset();
    onClose();
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{text.title()}</DialogTitle>
        </DialogHeader>
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            // Kept until it goes through: a wrong code or a dropped connection
            // must not cost the password and a trip back to the authenticator.
            mutation.mutate(
              { body: needsCode ? { password, code } : { password } },
              {
                onSuccess: () => {
                  setPassword('');
                  setCode('');
                },
              },
            );
          }}
        >
          <p className="text-muted-foreground">{text.note()}</p>
          <TextField
            label={m.field_current_password()}
            type="password"
            autoComplete="current-password"
            value={password}
            onValueChange={(v) => {
              setPassword(v);
              mutation.reset();
            }}
            error={mutation.isError ? errorMessage(mutation.error) : undefined}
          />
          {needsCode && (
            <TextField
              label={m.code_app_label()}
              hint={m.twofactor_confirm_code_hint()}
              autoComplete="one-time-code"
              maxLength={20}
              value={code}
              onValueChange={(v) => {
                setCode(v);
                mutation.reset();
              }}
            />
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={!password || (needsCode && !code.trim()) || mutation.isPending}>
              {text.confirm()}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
