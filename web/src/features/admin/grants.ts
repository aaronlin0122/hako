import type { Permissions } from '@/api/client';
import { permissionParts } from '@/features/auth/permissions';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

/**
 * Everything permissions grant, as one line: 看動漫、上傳（20 GB）、建立分享連結, ….
 * upload, when given, words the upload part instead (with what is used).
 */
export function grantSummary(p: Permissions, upload?: string): string {
  const parts = permissionParts(p);
  if (p.canUpload) {
    const quota = p.uploadQuotaBytes > 0 ? formatBytes(p.uploadQuotaBytes) : m.quota_unlimited();
    parts.push(upload ?? m.perm_sum_upload({ quota }));
    if (p.canOrganize) parts.push(m.perm_sum_organize());
    if (p.canTrash) parts.push(m.perm_sum_trash());
    if (p.skipReview) parts.push(m.perm_sum_skip_review());
    if (p.canShare) parts.push(m.perm_sum_share());
  }
  return parts.length > 0 ? parts.join(m.list_separator()) : m.users_nothing();
}
