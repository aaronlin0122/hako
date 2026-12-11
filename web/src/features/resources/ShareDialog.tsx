import { useQueryClient } from '@tanstack/react-query';
import { copyText } from '@/lib/clipboard';
import { useState } from 'react';
import { $api, errorMessage, type ShareLink } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Field } from '@/components/ui/field';
import { Pills } from '@/components/ui/pills';
import { formatDate } from '@/lib/format';
import { HomeOnlyNote, useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';

type Expiry = '1d' | '7d' | '30d' | 'never';

const expiryOptions: readonly { value: Expiry; label: string }[] = [
  { value: '1d', label: m.share_expiry_1d() },
  { value: '7d', label: m.share_expiry_7d() },
  { value: '30d', label: m.share_expiry_30d() },
  { value: 'never', label: m.share_expiry_never() },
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
    <Dialog open={open} onClose={close} title={m.share_create_title()}>
      {create.data ? (
        <>
          <p className="text-muted-foreground">
            {m.share_created({ title, password: password ? m.share_created_password() : '' })}
          </p>
          <input
            readOnly
            value={link}
            aria-label={m.share_link()}
            onFocus={(e) => e.target.select()}
            className="h-11 rounded-lg border border-border bg-muted px-3 font-mono text-[13px]"
          />
          <HomeOnlyNote show={homeOnly} />
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={close}>
              {m.common_done()}
            </Button>
            <Button
              onClick={() => {
                void copyText(link).then(() => setCopied(true));
              }}
            >
              {copied ? m.common_copied() : m.common_copy_link()}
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
            <span className="font-medium">{m.share_expiry()}</span>
            <Pills label={m.share_expiry()} options={expiryOptions} value={expires} onChange={setExpires} />
          </div>
          <Field
            label={m.share_password()}
            type="text"
            autoComplete="off"
            maxLength={64}
            value={password}
            onValueChange={setPassword}
            hint={m.share_password_hint()}
          />
          {create.isError && (
            <p role="alert" className="text-primary">
              {errorMessage(create.error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={close}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {create.isPending ? m.common_creating() : m.share_create()}
            </Button>
          </div>
        </form>
      )}
      {links.data && links.data.length > 0 && (
        <section className="flex flex-col gap-2 border-t border-border-soft pt-4">
          <h3 className="font-medium">{m.share_active()}</h3>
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
    <li className="flex items-center gap-3 border-b border-border-soft py-2 text-muted-foreground last:border-b-0">
      <span className="flex-1">
        {m.share_link_created({ date: formatDate(link.createdAt) })} ·{' '}
        {link.expiresAt ? m.share_link_expires({ date: formatDate(link.expiresAt) }) : m.share_expiry_never()}
        {link.hasPassword ? m.share_link_has_password() : ''}
      </span>
      <Button
        size="sm"
        variant="danger"
        disabled={revoke.isPending}
        onClick={() => revoke.mutate({ params: { path: { id: link.id } } })}
      >
        {m.common_disable()}
      </Button>
    </li>
  );
}
