import type { components } from '@/api/schema.gen';
import { m } from '@/paraglide/messages';

type Entry = components['schemas']['ActivityEntry'];
export type ActivityGroup = 'logins' | 'accounts' | 'media' | 'resources';

export const activityGroups: readonly { value: ActivityGroup | undefined; label: string }[] = [
  { value: undefined, label: m.activity_group_all() },
  { value: 'logins', label: m.activity_group_logins() },
  { value: 'accounts', label: m.activity_group_accounts() },
  { value: 'media', label: m.activity_group_media() },
  { value: 'resources', label: m.activity_group_resources() },
];

/** What happened, as a short phrase. */
export const actionLabel: Record<Entry['action'], string> = {
  login: m.activity_login(),
  login_failed: m.activity_login_failed(),
  login_locked: m.activity_login_locked(),
  logout: m.activity_logout(),
  session_ended: m.activity_session_ended(),
  setup: m.activity_setup(),
  invite_created: m.activity_invite_created(),
  invite_revoked: m.activity_invite_revoked(),
  invite_accepted: m.activity_invite_accepted(),
  permissions_changed: m.activity_permissions_changed(),
  user_disabled: m.activity_user_disabled(),
  user_enabled: m.activity_user_enabled(),
  reset_link_created: m.activity_reset_link_created(),
  password_reset: m.activity_password_reset(),
  password_changed: m.activity_password_changed(),
  display_name_changed: m.activity_display_name_changed(),
  lock_lifted: m.activity_lock_lifted(),
  session_lifetimes_changed: m.activity_session_lifetimes_changed(),
  two_factor_enabled: m.activity_two_factor_enabled(),
  two_factor_disabled: m.activity_two_factor_disabled(),
  recovery_codes_renewed: m.activity_recovery_codes_renewed(),
  passkey_added: m.activity_passkey_added(),
  passkey_removed: m.activity_passkey_removed(),
  watch: m.activity_watch(),
  download: m.activity_download(),
  zip: m.activity_zip(),
  resource_submitted: m.activity_resource_submitted(),
  resource_approved: m.activity_resource_approved(),
  resource_rejected: m.activity_resource_rejected(),
  review_undone: m.activity_review_undone(),
  resource_deleted: m.activity_resource_deleted(),
  share_created: m.activity_share_created(),
  share_revoked: m.activity_share_revoked(),
};

/** Entries that are worth a second look. */
export const isWarning = (e: Entry) => e.action === 'login_failed' || e.action === 'login_locked';

export const originLabel: Record<Entry['origin'], string> = {
  loopback: m.activity_origin_loopback(),
  lan: m.activity_origin_lan(),
  tailscale: 'Tailscale',
  public: m.activity_origin_public(),
};

/** Who did it, for a line of the log. */
export function actorLabel(e: Entry): string {
  if (e.action === 'login_failed' || e.action === 'login_locked')
    return e.actor ? m.activity_actor({ name: e.actor }) : m.activity_no_username();
  return e.actor || m.activity_guest();
}

/** What an entry is about, in words: its subject, with what its detail adds. */
export function subjectLabel(e: Entry): string {
  const d = e.detail;
  if (d.method) return d.method === 'passkey' ? m.activity_method_passkey() : m.activity_method_two_factor();
  if (d.episode) return m.activity_watch_episode({ title: e.subject, episode: d.episode });
  if (d.friendDays && d.adminDays) return m.activity_lifetimes({ friend: d.friendDays, admin: d.adminDays });
  return e.subject;
}
