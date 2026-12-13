import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { SharesPage } from '@/features/admin/SharesPage';

export const Route = createFileRoute('/_app/admin/shares')({
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/shares')),
  component: SharesPage,
});
