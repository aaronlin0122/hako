import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { InboxPage } from '@/features/admin/InboxPage';

export const Route = createFileRoute('/_app/admin/inbox')({
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/inbox')),
  component: InboxPage,
});
