import { Link } from '@tanstack/react-router';
import { Card } from '@/components/ui/card';
import type { ReactNode } from 'react';
import { Check } from 'lucide-react';
import { failureMessage, type Attention } from '@/api/client';
import { formatBytes, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';

function attentionText(a: Attention): ReactNode {
  switch (a.kind) {
    case 'library_missing':
      return m.attention_library_missing({ path: a.path ?? '' });
    case 'reviews_waiting':
      return m.attention_reviews_waiting({ count: a.count ?? 0 });
    case 'jobs_failed':
      return m.attention_jobs_failed({ count: a.count ?? 0 });
    case 'library_low_space':
      return m.attention_library_low_space({ free: formatBytes(a.freeBytes ?? 0) });
    case 'data_low_space':
      return m.attention_data_low_space({ free: formatBytes(a.freeBytes ?? 0) });
    case 'backup_off':
      return m.attention_backup_off();
    case 'backup_held':
      return m.attention_backup_held();
    case 'backup_failed':
      return m.attention_backup_failed({ reason: a.error ? failureMessage(a.error) : '' });
    case 'backup_overdue':
      return m.attention_backup_overdue({ when: a.date ? formatWhen(a.date) : '' });
    case 'backup_low_space':
      return m.attention_backup_low_space();
    case 'backup_resources_failed':
      return m.attention_backup_resources_failed({ reason: a.error ? failureMessage(a.error) : '' });
    case 'update_available':
      return m.attention_update_available({ version: a.version ?? '' });
    case 'update_token_needed':
      return m.attention_update_token_needed();
    case 'update_token_expiring':
      return m.attention_update_token_expiring({ when: a.date ? formatWhen(a.date) : '' });
    case 'cert_overdue':
      return m.attention_cert_overdue({ when: a.date ? formatWhen(a.date) : '' });
    case 'ffmpeg_failed':
      return m.attention_ffmpeg_failed({ reason: a.error ? failureMessage(a.error) : '' });
  }
}

function AttentionAction({ item }: { item: Attention }) {
  const cls =
    'shrink-0 text-[13px] text-foreground underline underline-offset-4 pointer-coarse:-my-2.5 pointer-coarse:py-2.5';
  switch (item.kind) {
    case 'reviews_waiting':
      return (
        <Link to="/admin/review" className={cls}>
          {m.attention_open_review()}
        </Link>
      );
    case 'jobs_failed':
      return (
        <Link to="/admin/tasks" className={cls}>
          {m.attention_open_tasks()}
        </Link>
      );
    case 'library_missing':
    case 'library_low_space':
      return (
        <Link to="/admin/settings" hash="library" className={cls}>
          {m.attention_open_settings()}
        </Link>
      );
    case 'cert_overdue':
      return (
        <Link to="/admin/settings" hash="network" className={cls}>
          {m.attention_open_settings()}
        </Link>
      );
    default:
      return (
        <Link to="/admin/settings" hash="system" className={cls}>
          {m.attention_open_settings()}
        </Link>
      );
  }
}

/** What only the admin can deal with, each with where to deal with it. */
export function AttentionList({ items }: { items: Attention[] }) {
  if (items.length === 0) {
    return (
      <Card render={<p />} className="flex items-center gap-3 px-4 py-3.5 text-muted-foreground">
        <Check size={20} className="text-primary" />
        {m.attention_none()}
      </Card>
    );
  }
  return (
    <Card render={<ul />} variant="list" className="border-primary/30">
      {items.map((a) => (
        <li key={a.kind} className="flex items-center gap-4 px-4 py-3.5">
          <span className="size-2 shrink-0 rounded-full bg-destructive" aria-hidden />
          <span className="min-w-0 flex-1 text-foreground wrap-anywhere">{attentionText(a)}</span>
          <AttentionAction item={a} />
        </li>
      ))}
    </Card>
  );
}
