import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Field } from '@/components/ui/field';
import { QrCode } from './QrCode';

export const twoFactorQuery = $api.queryOptions('get', '/auth/two-factor');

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
        <h2 className="text-xl font-semibold">兩步驟驗證</h2>
        <p className="text-fg-subtle">
          登入時除了密碼，還要輸入手機驗證器 App（例如 Google Authenticator、Microsoft Authenticator）上的 6
          位數字。就算密碼外流，別人也登不進來。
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
            <span className="font-medium text-ok">已開啟</span>
            <span className="text-fg-muted"> · 還有 {st.recoveryLeft} 組復原碼可用</span>
          </p>
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => setAsking('recovery')}>
              重新產生復原碼
            </Button>
            <Button variant="outline" onClick={() => setAsking('disable')}>
              關閉兩步驟驗證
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
          開啟兩步驟驗證
        </Button>
        {begin.isError && (
          <span role="alert" className="text-accent">
            {errorMessage(begin.error)}
          </span>
        )}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-5 rounded-lg border border-line p-5">
      <div className="flex flex-wrap items-start gap-6">
        <QrCode text={begin.data.uri} label="加入驗證器 App 的 QR code" />
        <ol className="flex min-w-[240px] flex-1 list-decimal flex-col gap-2 pl-5 text-fg-muted">
          <li>在手機打開驗證器 App，選「加入帳號」或「掃描 QR code」。</li>
          <li>
            掃左邊的 QR code。不能掃的話，改成手動輸入這串金鑰：
            <code className="mt-1.5 block font-mono text-[13px] break-all text-fg select-all">{begin.data.key}</code>
          </li>
          <li>App 會出現「hako」，把上面的 6 位數字填到下面。</li>
        </ol>
      </div>
      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          enable.mutate({ body: { code: code.trim() } });
        }}
      >
        <Field
          label="驗證碼"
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
          {enable.isPending ? '確認中…' : '確認並開啟'}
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
    const url = URL.createObjectURL(new Blob([`hako 復原碼（每組只能用一次）\n\n${text}\n`], { type: 'text/plain' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = 'hako-復原碼.txt';
    a.click();
    URL.revokeObjectURL(url);
  };
  return (
    <div className="flex flex-col gap-4 rounded-lg border border-line p-5">
      <div className="flex flex-col gap-1">
        <span className="font-semibold">請把這些復原碼存好</span>
        <span className="text-fg-muted">
          手機不見時，可以用其中一組代替驗證碼登入，每組只能用一次。離開這一頁後就看不到了。
        </span>
      </div>
      <ul className="grid grid-cols-2 gap-x-8 gap-y-1.5 font-mono text-[15px] sm:grid-cols-[repeat(2,max-content)]">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" onClick={download}>
          下載文字檔
        </Button>
        <Button variant="outline" onClick={() => void navigator.clipboard.writeText(text).then(() => setCopied(true))}>
          {copied ? '已複製' : '複製'}
        </Button>
        <Button onClick={onDone}>我已經存好了</Button>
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
  const m = action === 'disable' ? disable : renew;
  const close = () => {
    setPassword('');
    disable.reset();
    renew.reset();
    onClose();
  };

  return (
    <Dialog open={open} onClose={close} title={action === 'disable' ? '關閉兩步驟驗證' : '重新產生復原碼'}>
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
        <p className="text-fg-muted">
          {action === 'disable' ? '關閉後，登入只需要密碼。' : '舊的復原碼會全部失效，換成 10 組新的。'}
        </p>
        <Field
          label="目前的密碼"
          type="password"
          autoComplete="current-password"
          value={password}
          onValueChange={(v) => {
            setPassword(v);
            m.reset();
          }}
          error={m.isError ? errorMessage(m.error) : undefined}
        />
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>
            取消
          </Button>
          <Button type="submit" disabled={!password || m.isPending}>
            {action === 'disable' ? '確定關閉' : '產生新的復原碼'}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
