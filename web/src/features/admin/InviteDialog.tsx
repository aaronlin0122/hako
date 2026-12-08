import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, errorMessage, unwrap } from '@/api/client';
import { invitesQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog } from '@/components/ui/dialog';
import { Field } from '@/components/ui/field';
import { Pills } from '@/components/ui/pills';

const GB = 1024 ** 3;
const quotaOptions = [
  { value: 5 * GB, label: '5 GB' },
  { value: 20 * GB, label: '20 GB' },
  { value: 100 * GB, label: '100 GB' },
  { value: 0, label: '不限' },
] as const;

type InviteDialogProps = { open: boolean; onClose: () => void };

/** Choose permissions, then show the one-time invite link. */
export function InviteDialog({ open, onClose }: InviteDialogProps) {
  const [note, setNote] = useState('');
  const [canWatchAnime, setCanWatchAnime] = useState(true);
  const [canUpload, setCanUpload] = useState(false);
  const [quota, setQuota] = useState<number>(20 * GB);
  const [copied, setCopied] = useState(false);
  const queryClient = useQueryClient();

  const create = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST('/admin/invites', {
          body: {
            note: note.trim(),
            permissions: { canWatchAnime, canUpload, uploadQuotaBytes: canUpload ? quota : 0 },
          },
        }),
      ),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: invitesQuery.queryKey }),
  });

  const close = () => {
    onClose();
    create.reset();
    setNote('');
    setCanWatchAnime(true);
    setCanUpload(false);
    setQuota(20 * GB);
    setCopied(false);
  };

  const link = create.data ? `${window.location.origin}/invite/${create.data.token}` : '';

  const copy = async () => {
    await navigator.clipboard.writeText(link);
    setCopied(true);
  };

  return (
    <Dialog open={open} onClose={close} title={create.data ? '邀請連結' : '邀請朋友'}>
      {create.data ? (
        <>
          <p className="text-fg-muted">把這個連結傳給朋友。連結只會顯示這一次，7 天後失效，用過一次就不能再用。</p>
          <input
            readOnly
            value={link}
            aria-label="邀請連結"
            onFocus={(e) => e.target.select()}
            className="h-11 rounded-lg border border-line bg-surface px-3 font-mono text-[13px]"
          />
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={close}>
              完成
            </Button>
            <Button onClick={() => void copy()}>{copied ? '已複製' : '複製連結'}</Button>
          </div>
        </>
      ) : (
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <Field
            label="備註"
            hint="只有你看得到，用來記得這是給誰的。"
            maxLength={40}
            value={note}
            onValueChange={setNote}
          />
          <fieldset className="flex flex-col gap-3">
            <legend className="pb-3 font-medium">可以做什麼</legend>
            <Checkbox checked disabled>
              下載資源
            </Checkbox>
            <Checkbox checked={canWatchAnime} onCheckedChange={setCanWatchAnime}>
              看動漫
            </Checkbox>
            <Checkbox checked={canUpload} onCheckedChange={setCanUpload}>
              上傳檔案（要你核准才會公開）
            </Checkbox>
          </fieldset>
          {canUpload && (
            <div className="flex flex-col gap-2">
              <span className="font-medium">上傳上限</span>
              <Pills label="上傳上限" options={quotaOptions} value={quota} onChange={setQuota} />
            </div>
          )}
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
              {create.isPending ? '建立中…' : '建立邀請連結'}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
