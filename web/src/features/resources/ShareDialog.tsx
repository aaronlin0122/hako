import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type ShareLink } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Field } from '@/components/ui/field';
import { Pills } from '@/components/ui/pills';
import { formatDate } from '@/lib/format';
import { HomeOnlyNote, useLinkBase } from '@/features/shell/links';

type Expiry = '1d' | '7d' | '30d' | 'never';

const expiryOptions: readonly { value: Expiry; label: string }[] = [
  { value: '1d', label: '1 天' },
  { value: '7d', label: '7 天' },
  { value: '30d', label: '30 天' },
  { value: 'never', label: '永久' },
];

type ShareDialogProps = { resourceId: number; title: string; open: boolean; onClose: () => void };

/** Make a share link for someone without an account, and see the live ones. */
export function ShareDialog({ resourceId, title, open, onClose }: ShareDialogProps) {
  const [expires, setExpires] = useState<Expiry>('7d');
  const [password, setPassword] = useState('');
  const [copied, setCopied] = useState(false);
  const queryClient = useQueryClient();
  const links = $api.useQuery(
    'get',
    '/resources/{id}/shares',
    { params: { path: { id: resourceId } } },
    { enabled: open },
  );

  const create = $api.useMutation('post', '/resources/{id}/shares', {
    onSuccess: () => invalidatePaths(queryClient, '/resources'),
  });

  const close = () => {
    onClose();
    create.reset();
    setExpires('7d');
    setPassword('');
    setCopied(false);
  };

  const { base, homeOnly } = useLinkBase();
  const link = create.data ? `${base}/s/${create.data.token}` : '';

  return (
    <Dialog open={open} onClose={close} title="建立分享連結">
      {create.data ? (
        <>
          <p className="text-fg-muted">
            拿到連結的人不用帳號就能下載「{title}」，但只看得到這一項。連結只會顯示這一次
            {password ? '，記得另外告訴對方密碼' : ''}。
          </p>
          <input
            readOnly
            value={link}
            aria-label="分享連結"
            onFocus={(e) => e.target.select()}
            className="h-11 rounded-lg border border-line bg-surface px-3 font-mono text-[13px]"
          />
          <HomeOnlyNote show={homeOnly} />
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={close}>
              完成
            </Button>
            <Button
              onClick={() => {
                void navigator.clipboard.writeText(link).then(() => setCopied(true));
              }}
            >
              {copied ? '已複製' : '複製連結'}
            </Button>
          </div>
        </>
      ) : (
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate({
              params: { path: { id: resourceId } },
              body: { expires, password: password || undefined },
            });
          }}
        >
          <div className="flex flex-col gap-2">
            <span className="font-medium">有效期限</span>
            <Pills label="有效期限" options={expiryOptions} value={expires} onChange={setExpires} />
          </div>
          <Field
            label="密碼（可不填）"
            type="text"
            autoComplete="off"
            maxLength={64}
            value={password}
            onValueChange={setPassword}
            hint="有密碼的話，打開連結要先輸入。"
          />
          {create.isError && (
            <p role="alert" className="text-accent">
              {errorMessage(create.error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={close}>
              取消
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {create.isPending ? '建立中…' : '建立連結'}
            </Button>
          </div>
        </form>
      )}
      {links.data && links.data.length > 0 && (
        <section className="flex flex-col gap-2 border-t border-line-soft pt-4">
          <h3 className="font-medium">還能用的連結</h3>
          <ul className="flex flex-col">
            {links.data.map((l) => (
              <LiveLink key={l.id} link={l} />
            ))}
          </ul>
        </section>
      )}
    </Dialog>
  );
}

function LiveLink({ link }: { link: ShareLink }) {
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/shares/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/resources'),
  });
  return (
    <li className="flex items-center gap-3 border-b border-line-soft py-2 text-fg-muted last:border-b-0">
      <span className="flex-1">
        {formatDate(link.createdAt)}建立 · {link.expiresAt ? `${formatDate(link.expiresAt)}到期` : '永久'}
        {link.hasPassword ? ' · 有密碼' : ''}
      </span>
      <Button
        size="sm"
        variant="danger"
        disabled={revoke.isPending}
        onClick={() => revoke.mutate({ params: { path: { id: link.id } } })}
      >
        停用
      </Button>
    </li>
  );
}
