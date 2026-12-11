import type { components } from '@/api/schema.gen';

type Entry = components['schemas']['ActivityEntry'];
export type ActivityGroup = 'logins' | 'accounts' | 'media' | 'resources';

export const activityGroups: readonly { value: ActivityGroup | undefined; label: string }[] = [
  { value: undefined, label: '全部' },
  { value: 'logins', label: '登入' },
  { value: 'accounts', label: '帳號與權限' },
  { value: 'media', label: '觀看與下載' },
  { value: 'resources', label: '資源與分享' },
];

/** What happened, as a short phrase. */
export const actionLabel: Record<Entry['action'], string> = {
  login: '登入',
  login_failed: '登入失敗',
  login_locked: '登入被鎖住',
  logout: '登出',
  session_ended: '登出另一台裝置',
  setup: '完成第一次設定',
  invite_created: '建立邀請',
  invite_revoked: '作廢邀請',
  invite_accepted: '接受邀請，建立帳號',
  permissions_changed: '修改權限',
  user_disabled: '停用帳號',
  user_enabled: '恢復帳號',
  reset_link_created: '產生重設密碼連結',
  password_reset: '用重設連結設定密碼',
  password_changed: '改密碼',
  lock_lifted: '解除登入封鎖',
  session_lifetimes_changed: '修改登入有效期',
  two_factor_enabled: '開啟兩步驟驗證',
  two_factor_disabled: '關閉兩步驟驗證',
  recovery_codes_renewed: '重新產生復原碼',
  passkey_added: '新增通行金鑰',
  passkey_removed: '移除通行金鑰',
  watch: '看',
  download: '下載',
  zip: '下載全部（ZIP）',
  resource_submitted: '送出資源',
  resource_approved: '核准',
  resource_rejected: '拒絕',
  review_undone: '復原審核',
  resource_deleted: '刪除資源',
  share_created: '建立分享連結',
  share_revoked: '停用分享連結',
};

/** Entries that are worth a second look. */
export const isWarning = (e: Entry) => e.action === 'login_failed' || e.action === 'login_locked';

export const originLabel: Record<Entry['origin'], string> = {
  loopback: '這台電腦',
  lan: '家中網路',
  tailscale: 'Tailscale',
  public: '外網',
};

/** Who did it, for a line of the log. */
export function actorLabel(e: Entry): string {
  if (e.action === 'login_failed' || e.action === 'login_locked') return e.actor ? `「${e.actor}」` : '（沒填帳號）';
  return e.actor || '訪客（分享連結）';
}
