import { useQueryClient } from '@tanstack/react-query';
import { copyText } from '@/lib/clipboard';
import { useState } from 'react';
import { $api, errorMessage, type ShareLink } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Facts } from '@/components/ui/facts';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { Pills } from '@/components/ui/pills';
import { formatDate, formatWhen } from '@/lib/format';
import { LinkBox, useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';

type Expiry = '1d' | '7d' | '30d' | 'never';

const expiryOptions: readonly { value: Expiry; label: string }[] = [
  { value: '1d', label: m.share_expiry_1d() },
  { value: '7d', label: m.share_expiry_7d() },
  { value: '30d', label: m.share_expiry_30d() },
  { value: 'never', label: m.share_expiry_never() },
];

/** What a link opens: a resource, or a manga series or anime work (only the admin shares those). */
type Target = { kind: 'resource' | 'manga' | 'anime'; id: number };

type ShareDialogProps = { target: Target; title: string; open: boolean; onClose: () => void };

/** Make a share link for someone without an account, and see the live ones. */
export function ShareDialog({ target, title, open, onClose }: ShareDialogProps) {
  const [expires, setExpires] = useState<Expiry>('7d');
  const [password, setPassword] = useState('');
  // As the server counts: code points (Go runes), not UTF-16 units.
  const tooShort = password !== '' && Array.from(password).length < 4;
  // A resource is shared to download; a series or a work to read or watch, and to save only if asked.
  const [canDownload, setCanDownload] = useState(false);
  const [copied, setCopied] = useState(false);
  const queryClient = useQueryClient();
  const params = { params: { path: { id: target.id } } };
  const resourceLinks = $api.useQuery('get', '/resources/{id}/shares', params, {
    enabled: open && target.kind === 'resource',
  });
  const mangaLinks = $api.useQuery('get', '/admin/manga/{id}/shares', params, {
    enabled: open && target.kind === 'manga',
  });
  const animeLinks = $api.useQuery('get', '/admin/anime/works/{id}/shares', params, {
    enabled: open && target.kind === 'anime',
  });
  const links = { resource: resourceLinks, manga: mangaLinks, anime: animeLinks }[target.kind];

  const onSuccess = () => invalidatePaths(queryClient, '/resources', '/admin/manga', '/admin/anime', '/admin/shares');
  const shareResource = $api.useMutation('post', '/resources/{id}/shares', { onSuccess });
  const shareManga = $api.useMutation('post', '/admin/manga/{id}/shares', { onSuccess });
  const shareAnime = $api.useMutation('post', '/admin/anime/works/{id}/shares', { onSuccess });
  const create = { resource: shareResource, manga: shareManga, anime: shareAnime }[target.kind];
  // Only a resource is always shared to download.
  const optional = target.kind !== 'resource';
  const readOnly = optional && !(create.data?.link.canDownload ?? canDownload);

  const close = () => {
    onClose();
    create.reset();
    setExpires('7d');
    setPassword('');
    setCanDownload(false);
    setCopied(false);
  };

  const { base, homeOnly } = useLinkBase();
  const link = create.data ? `${base}/s/${create.data.token}` : '';

  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.share_create_title()}</DialogTitle>
        </DialogHeader>
        {create.data ? (
          <>
            <p className="text-muted-foreground">
              {(readOnly ? m.share_created_read : m.share_created)({
                title,
                password: password ? m.share_created_password() : '',
              })}
            </p>
            <LinkBox link={link} label={m.share_link()} homeOnly={homeOnly} />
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
              const body = { expires, password: password || undefined };
              if (target.kind === 'manga') shareManga.mutate({ ...params, body: { ...body, canDownload } });
              else if (target.kind === 'anime') shareAnime.mutate({ ...params, body: { ...body, canDownload } });
              else shareResource.mutate({ ...params, body });
            }}
          >
            <div className="flex flex-col gap-2">
              <span className="font-medium">{m.share_expiry()}</span>
              <Pills label={m.share_expiry()} options={expiryOptions} value={expires} onChange={setExpires} />
            </div>
            <TextField
              label={m.share_password()}
              type="text"
              autoComplete="off"
              maxLength={64}
              value={password}
              onValueChange={setPassword}
              hint={m.share_password_hint()}
            />
            {optional && (
              <div className="flex flex-col gap-1">
                <Label className="cursor-pointer gap-2.5 font-normal">
                  <Checkbox checked={canDownload} onCheckedChange={setCanDownload} />
                  {m.share_can_download()}
                </Label>
                <p className="pl-[26px] text-[13px] text-subtle-foreground">{m.share_can_download_hint()}</p>
              </div>
            )}
            {create.isError && (
              <p role="alert" className="text-destructive">
                {errorMessage(create.error)}
              </p>
            )}
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={close}>
                {m.common_cancel()}
              </Button>
              <Button type="submit" disabled={create.isPending || tooShort}>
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
                <LiveLink key={l.id} link={l} readOnly={optional && !l.canDownload} />
              ))}
            </ul>
          </section>
        )}
      </DialogContent>
    </Dialog>
  );
}

function LiveLink({ link, readOnly }: { link: ShareLink; readOnly: boolean }) {
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/shares/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/resources', '/admin/manga', '/admin/anime', '/admin/shares'),
  });
  return (
    <li className="flex items-center gap-3 border-b border-border-soft py-2 text-muted-foreground last:border-b-0">
      <span className="flex-1">
        <Facts
          items={[
            m.share_link_created({ date: formatDate(link.createdAt) }),
            link.expiresAt ? m.share_link_expires({ date: formatDate(link.expiresAt) }) : m.share_expiry_never(),
            link.hasPassword && m.share_link_has_password(),
            readOnly ? m.share_link_read_only() : shareUse(link),
          ]}
        />
      </span>
      {link.revocable && (
        <Button
          size="sm"
          variant="destructive"
          disabled={revoke.isPending}
          onClick={() => revoke.mutate({ params: { path: { id: link.id } } })}
        >
          {m.common_disable()}
        </Button>
      )}
    </li>
  );
}

/**
 * How much a link was used: "下載 3 次，最後 昨天 08:58", or that nobody
 * has yet; nothing for a link made before downloads were counted.
 */
export function shareUse({ downloads, lastDownloadAt }: Pick<ShareLink, 'downloads' | 'lastDownloadAt'>): string {
  if (downloads === undefined) return '';
  return lastDownloadAt && downloads > 0
    ? m.share_link_downloads({ count: downloads, when: formatWhen(lastDownloadAt) })
    : m.share_link_unused();
}
