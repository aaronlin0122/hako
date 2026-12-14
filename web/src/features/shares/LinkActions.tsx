import { useQueryClient } from '@tanstack/react-query';
import { Ellipsis } from 'lucide-react';
import { useState } from 'react';
import { $api, errorMessage, type ShareLink } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Facts } from '@/components/ui/facts';
import { Label } from '@/components/ui/label';
import { Pills } from '@/components/ui/pills';
import { TextField } from '@/components/ui/text-field';
import { originLabel } from '@/features/admin/activity';
import { formatDate, formatWhen } from '@/lib/format';
import { useArmed } from '@/lib/use-armed';
import { m } from '@/paraglide/messages';
import { CopyLink, sharePaths } from './ShareTable';

/** What the actions need of a link, listed with its target or under it. */
type Actionable = Pick<
  ShareLink,
  'id' | 'token' | 'editable' | 'revocable' | 'expiresAt' | 'hasPassword' | 'canDownload' | 'public'
> & { kind: 'resource' | 'manga' | 'anime' };

/**
 * A live link's buttons: copy it again, and behind "…" change it, see who
 * downloaded through it, or stop it.
 */
export function LinkActions({ link, title }: { link: Actionable; title?: string }) {
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/shares/{id}', {
    onSettled: () => invalidatePaths(queryClient, ...sharePaths),
  });
  const [open, setOpen] = useState<'edit' | 'log' | null>(null);
  // Stopping a link cannot be undone: the first tap asks, the menu stays open.
  const [confirming, setConfirming] = useArmed<true>();
  const named = (action: string) => (title ? m.common_action_for({ action, name: title }) : action);
  return (
    <div className="flex shrink-0 items-center justify-end gap-2">
      {link.token && <CopyLink token={link.token} title={title} />}
      {(link.editable || link.revocable) && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<Button size="icon-sm" variant="outline" aria-label={named(m.share_link_more())} />}
          >
            <Ellipsis />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {link.editable && (
              <DropdownMenuItem onClick={() => setOpen('edit')}>{m.share_link_edit()}</DropdownMenuItem>
            )}
            {link.revocable && <DropdownMenuItem onClick={() => setOpen('log')}>{m.share_link_log()}</DropdownMenuItem>}
            {link.revocable && (
              <DropdownMenuItem
                className="text-destructive"
                disabled={revoke.isPending}
                closeOnClick={!!confirming}
                onClick={() =>
                  confirming ? revoke.mutate({ params: { path: { id: link.id } } }) : setConfirming(true)
                }
              >
                {confirming ? m.common_confirm_disable() : m.common_disable()}
              </DropdownMenuItem>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {revoke.isError && (
        <p role="alert" className="text-[13px] text-destructive">
          {errorMessage(revoke.error)}
        </p>
      )}
      {open === 'edit' && <EditDialog link={link} onClose={() => setOpen(null)} />}
      {open === 'log' && <DownloadLog id={link.id} onClose={() => setOpen(null)} />}
    </div>
  );
}

type Expiry = 'keep' | '1d' | '7d' | '30d' | 'never';
type PasswordChoice = 'keep' | 'set' | 'remove';

/** Changes a link's expiry, password or downloads; its address stays. */
function EditDialog({ link, onClose }: { link: Actionable; onClose: () => void }) {
  const [expires, setExpires] = useState<Expiry>('keep');
  const [choice, setChoice] = useState<PasswordChoice>('keep');
  const [password, setPassword] = useState('');
  const [canDownload, setCanDownload] = useState(link.canDownload);
  const queryClient = useQueryClient();
  const update = $api.useMutation('patch', '/shares/{id}', {
    onSuccess: async () => {
      await invalidatePaths(queryClient, ...sharePaths);
      onClose();
    },
  });
  // As the server counts: code points (Go runes), not UTF-16 units.
  const tooShort = choice === 'set' && Array.from(password).length < 4;
  const current = link.expiresAt ? m.share_link_expires({ date: formatDate(link.expiresAt) }) : m.share_expiry_never();
  const expiryOptions: readonly { value: Expiry; label: string }[] = [
    { value: 'keep', label: m.share_edit_keep_expiry({ current }) },
    { value: '1d', label: m.share_expiry_1d() },
    { value: '7d', label: m.share_expiry_7d() },
    { value: '30d', label: m.share_expiry_30d() },
    { value: 'never', label: m.share_expiry_never() },
  ];
  const passwordOptions: readonly { value: PasswordChoice; label: string }[] = link.hasPassword
    ? [
        { value: 'keep', label: m.share_edit_password_keep() },
        { value: 'set', label: m.share_edit_password_change() },
        { value: 'remove', label: m.share_edit_password_remove() },
      ]
    : [
        { value: 'keep', label: m.share_edit_password_none() },
        { value: 'set', label: m.share_edit_password_set() },
      ];
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.share_edit_title()}</DialogTitle>
        </DialogHeader>
        <p className="text-muted-foreground">{m.share_edit_intro()}</p>
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            update.mutate({
              params: { path: { id: link.id } },
              body: {
                expires: expires === 'keep' ? undefined : expires,
                password: choice === 'set' ? password : choice === 'remove' ? '' : undefined,
                canDownload: link.kind !== 'resource' && canDownload !== link.canDownload ? canDownload : undefined,
              },
            });
          }}
        >
          <div className="flex flex-col gap-2">
            <span className="font-medium">{m.share_expiry()}</span>
            <Pills label={m.share_expiry()} options={expiryOptions} value={expires} onChange={setExpires} />
          </div>
          <div className="flex flex-col gap-2">
            <span className="font-medium">{m.share_edit_password()}</span>
            <Pills label={m.share_edit_password()} options={passwordOptions} value={choice} onChange={setChoice} />
            {choice === 'set' && (
              <TextField
                label={m.share_edit_new_password()}
                type="text"
                autoComplete="off"
                maxLength={64}
                value={password}
                onValueChange={setPassword}
                hint={m.share_edit_password_hint()}
              />
            )}
          </div>
          {link.kind !== 'resource' && (
            <div className="flex flex-col gap-1">
              <Label className="cursor-pointer gap-2.5 font-normal">
                <Checkbox checked={canDownload} onCheckedChange={setCanDownload} />
                {m.share_can_download()}
              </Label>
              <p className="pl-[26px] text-[13px] text-subtle-foreground">{m.share_can_download_hint()}</p>
            </div>
          )}
          {update.isError && (
            <p role="alert" className="text-destructive">
              {errorMessage(update.error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={onClose}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={update.isPending || tooShort}>
              {update.isPending ? m.common_saving() : m.common_save()}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** The latest downloads made through a link: when, what, and from where. */
function DownloadLog({ id, onClose }: { id: number; onClose: () => void }) {
  const log = $api.useQuery('get', '/shares/{id}/downloads', { params: { path: { id } } });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.share_log_title()}</DialogTitle>
        </DialogHeader>
        {log.isError && (
          <p role="alert" className="text-destructive">
            {errorMessage(log.error)}
          </p>
        )}
        {log.data?.length === 0 && <p className="text-subtle-foreground">{m.share_log_empty()}</p>}
        {log.data && log.data.length > 0 && <p className="text-muted-foreground">{m.share_log_intro()}</p>}
        {log.data && log.data.length > 0 && (
          <ul className="-mx-1 flex max-h-[60vh] flex-col overflow-y-auto px-1">
            {log.data.map((d, i) => (
              <li key={i} className="flex flex-col gap-0.5 border-b border-border-soft py-2.5 last:border-b-0">
                <span className="wrap-break-word">{d.zip ? `${d.subject} · ${m.share_log_zip()}` : d.subject}</span>
                <span className="text-[13px] text-subtle-foreground">
                  <Facts items={[formatWhen(d.at), originLabel[d.origin], d.ip]} />
                </span>
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  );
}
