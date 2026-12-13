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
import { formatDate } from '@/lib/format';
import { sharePaths, shareUse } from './ShareTable';
import { LinkActions } from './LinkActions';
import { PublicPanel } from './PublicPanel';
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

  const onSuccess = () => invalidatePaths(queryClient, ...sharePaths);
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

  const listed = (links.data ?? []).filter((l) => !(optional && l.public));

  const { base, homeOnly } = useLinkBase();
  const link = create.data ? `${base}/s/${create.data.token}` : '';

  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.share_create_title()}</DialogTitle>
        </DialogHeader>
        {target.kind !== 'resource' && <WorkPublic kind={target.kind} id={target.id} />}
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
        {/* A series' or a work's public link is in the panel above. */}
        {listed.length > 0 && (
          <section className="flex flex-col gap-2 border-t border-border-soft pt-4">
            <h3 className="font-medium">{m.share_active()}</h3>
            <ul className="flex flex-col">
              {listed.map((l) => (
                <LiveLink key={l.id} link={l} kind={target.kind} />
              ))}
            </ul>
          </section>
        )}
      </DialogContent>
    </Dialog>
  );
}

function LiveLink({ link, kind }: { link: ShareLink; kind: Target['kind'] }) {
  const readOnly = kind !== 'resource' && !link.canDownload;
  return (
    <li className="flex items-center gap-3 border-b border-border-soft py-2 text-muted-foreground last:border-b-0">
      <span className="flex-1">
        <Facts
          items={[
            link.public && m.share_link_public(),
            m.share_link_created({ date: formatDate(link.createdAt) }),
            link.expiresAt ? m.share_link_expires({ date: formatDate(link.expiresAt) }) : m.share_expiry_never(),
            link.hasPassword && m.share_link_has_password(),
            readOnly ? m.share_link_read_only() : shareUse(link),
            link.tokenLost && m.share_link_old(),
          ]}
        />
      </span>
      <LinkActions link={{ ...link, kind }} />
    </li>
  );
}

/** Whether a series or a work is public, at the top of its share dialog (only the admin shares those). */
function WorkPublic({ kind, id }: { kind: 'manga' | 'anime'; id: number }) {
  const queryClient = useQueryClient();
  const params = { params: { path: { id } } };
  const manga = $api.useQuery('get', '/admin/manga/{id}/public', params, { enabled: kind === 'manga' });
  const anime = $api.useQuery('get', '/admin/anime/works/{id}/public', params, { enabled: kind === 'anime' });
  const onSuccess = () => invalidatePaths(queryClient, ...sharePaths);
  const setManga = $api.useMutation('put', '/admin/manga/{id}/public', { onSuccess });
  const setAnime = $api.useMutation('put', '/admin/anime/works/{id}/public', { onSuccess });
  const state = (kind === 'manga' ? manga : anime).data;
  const set = kind === 'manga' ? setManga : setAnime;
  if (!state) return null;
  return (
    <PublicPanel
      isPublic={state.public}
      token={state.token}
      canDownload={state.canDownload}
      pending={set.isPending}
      error={set.error}
      onChange={(next) =>
        set.mutate({ ...params, body: { public: next.public, canDownload: next.canDownload ?? false } })
      }
    />
  );
}
