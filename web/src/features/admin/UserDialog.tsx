import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type AdminUser } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog } from '@/components/ui/dialog';
import { Pills } from '@/components/ui/pills';
import { formatWhen } from '@/lib/format';
import { GB, quotaOptions } from './quota';
import { HomeOnlyNote, useLinkBase } from '@/features/shell/links';

type UserDialogProps = { user: AdminUser; onClose: () => void };

/** Change a friend's permissions and quota, or make a password reset link. */
export function UserDialog({ user, onClose }: UserDialogProps) {
  const [canWatchAnime, setCanWatchAnime] = useState(user.canWatchAnime);
  const [canUpload, setCanUpload] = useState(user.canUpload);
  const known = quotaOptions.some((o) => o.value === user.uploadQuotaBytes);
  const [quota, setQuota] = useState<number>(known ? user.uploadQuotaBytes : 20 * GB);
  const [copied, setCopied] = useState(false);
  const queryClient = useQueryClient();

  const save = $api.useMutation('put', '/admin/users/{id}/permissions', {
    onSuccess: async () => {
      await invalidatePaths(queryClient, '/admin/users');
      onClose();
    },
  });
  const reset = $api.useMutation('post', '/admin/users/{id}/password-reset');
  const { base, homeOnly } = useLinkBase();
  const resetLink = reset.data ? `${base}/reset/${reset.data.token}` : '';

  return (
    <Dialog open onClose={onClose} title={user.displayName}>
      <form
        className="flex flex-col gap-5"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({
            params: { path: { id: user.id } },
            body: { canWatchAnime, canUpload, uploadQuotaBytes: canUpload ? quota : 0 },
          });
        }}
      >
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
        {save.isError && (
          <p role="alert" className="text-accent">
            {errorMessage(save.error)}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button type="submit" disabled={save.isPending}>
            {save.isPending ? '儲存中…' : '儲存'}
          </Button>
        </div>
      </form>

      <section className="flex flex-col gap-3 border-t border-line-soft pt-5">
        <h3 className="font-medium">忘記密碼</h3>
        {reset.data ? (
          <>
            <p className="text-fg-muted">
              把這個連結傳給 {user.displayName}。只能用一次，{formatWhen(reset.data.expiresAt)}
              失效；設好新密碼後，其他裝置都會登出。
            </p>
            <input
              readOnly
              value={resetLink}
              aria-label="重設密碼連結"
              onFocus={(e) => e.target.select()}
              className="h-11 rounded-lg border border-line bg-surface px-3 font-mono text-[13px]"
            />
            <HomeOnlyNote show={homeOnly} />
            <Button
              className="self-end"
              onClick={() => {
                void navigator.clipboard.writeText(resetLink).then(() => setCopied(true));
              }}
            >
              {copied ? '已複製' : '複製連結'}
            </Button>
          </>
        ) : (
          <div className="flex items-center gap-3">
            <span className="flex-1 text-fg-muted">產生一個 24 小時內有效的重設密碼連結。</span>
            <Button
              variant="outline"
              disabled={reset.isPending}
              onClick={() => reset.mutate({ params: { path: { id: user.id } } })}
            >
              產生連結
            </Button>
          </div>
        )}
        {reset.isError && (
          <p role="alert" className="text-accent">
            {errorMessage(reset.error)}
          </p>
        )}
      </section>
    </Dialog>
  );
}
