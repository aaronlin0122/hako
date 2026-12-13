import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { copyText } from '@/lib/clipboard';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { QrCode } from '@/components/ui/qr-code';
import { sectionTitle } from '@/components/ui/headings';
import { m } from '@/paraglide/messages';
import { twoFactorQuery } from './queries';

/** Two-step verification with an authenticator app, for the admin. */
export function TwoFactorSection() {
  const { data: st } = useSuspenseQuery(twoFactorQuery);
  const [codes, setCodes] = useState<string[]>();
  const [asking, setAsking] = useState<'disable' | 'recovery'>();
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
        <RecoveryCodes
          codes={codes}
          onDone={() => {
            setCodes(undefined);
            void refresh();
          }}
        />
      ) : st.enabled ? (
        <div className="flex flex-col gap-3">
          <p>
            <span className="font-medium text-success">{m.twofactor_on()}</span>
            <span className="text-muted-foreground">{m.twofactor_recovery_left({ count: st.recoveryLeft })}</span>
          </p>
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => setAsking('recovery')}>
              {m.twofactor_renew()}
            </Button>
            <Button variant="outline" onClick={() => setAsking('disable')}>
              {m.twofactor_disable()}
            </Button>
          </div>
        </div>
      ) : (
        <Setup onEnabled={setCodes} />
      )}
      <PasswordDialog
        open={asking !== undefined}
        action={asking}
        onClose={() => setAsking(undefined)}
        onCodes={(c) => {
          setAsking(undefined);
          setCodes(c);
        }}
        onDisabled={() => {
          setAsking(undefined);
          void refresh();
        }}
      />
    </section>
  );
}

/** Show the key as a QR code, then confirm one code from the app. */
function Setup({ onEnabled }: { onEnabled: (codes: string[]) => void }) {
  const [code, setCode] = useState('');
  const begin = $api.useMutation('post', '/auth/two-factor/setup');
  const enable = $api.useMutation('post', '/auth/two-factor/enable', {
    onSuccess: (r) => onEnabled(r.codes),
  });

  if (!begin.data) {
    return (
      <div className="flex flex-col gap-2">
        <Button className="self-start" disabled={begin.isPending} onClick={() => begin.mutate({})}>
          {m.twofactor_enable()}
        </Button>
        {begin.isError && (
          <span role="alert" className="text-destructive">
            {errorMessage(begin.error)}
          </span>
        )}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-5 rounded-lg border border-border p-5">
      <div className="flex flex-wrap items-start gap-6">
        <QrCode text={begin.data.uri} label={m.twofactor_qr_label()} />
        <ol className="flex min-w-[240px] flex-1 list-decimal flex-col gap-2 pl-5 text-muted-foreground">
          <li>{m.twofactor_step_open()}</li>
          <li>
            {m.twofactor_step_scan()}
            <code className="mt-1.5 block font-mono text-[13px] break-all text-foreground select-all">
              {begin.data.key}
            </code>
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
          maxLength={6}
          value={code}
          onValueChange={(v) => {
            setCode(v.replace(/\D/g, ''));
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
  const [copied, setCopied] = useState(false);
  const text = codes.join('\n');
  const download = () => {
    const url = URL.createObjectURL(new Blob([`${m.twofactor_codes_file()}\n\n${text}\n`], { type: 'text/plain' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = m.twofactor_codes_filename();
    a.click();
    URL.revokeObjectURL(url);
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
        <Button variant="outline" onClick={() => void copyText(text).then(() => setCopied(true))}>
          {copied ? m.common_copied() : m.common_copy()}
        </Button>
        <Button onClick={onDone}>{m.twofactor_codes_done()}</Button>
      </div>
    </div>
  );
}

type PasswordDialogProps = {
  open: boolean;
  action: 'disable' | 'recovery' | undefined;
  onClose: () => void;
  onCodes: (codes: string[]) => void;
  onDisabled: () => void;
};

/** Ask for the password before turning it off or replacing the recovery codes. */
function PasswordDialog({ open, action, onClose, onCodes, onDisabled }: PasswordDialogProps) {
  const [password, setPassword] = useState('');
  const disable = $api.useMutation('post', '/auth/two-factor/disable', { onSuccess: onDisabled });
  const renew = $api.useMutation('post', '/auth/two-factor/recovery-codes', { onSuccess: (r) => onCodes(r.codes) });
  const mutation = action === 'disable' ? disable : renew;
  const close = () => {
    setPassword('');
    disable.reset();
    renew.reset();
    onClose();
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{action === 'disable' ? m.twofactor_disable() : m.twofactor_renew()}</DialogTitle>
        </DialogHeader>
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            const body = { body: { password } };
            if (action === 'disable') disable.mutate(body);
            else renew.mutate(body);
            setPassword('');
          }}
        >
          <p className="text-muted-foreground">
            {action === 'disable' ? m.twofactor_disable_note() : m.twofactor_renew_note()}
          </p>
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
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={!password || mutation.isPending}>
              {action === 'disable' ? m.twofactor_disable_confirm() : m.twofactor_renew_confirm()}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
