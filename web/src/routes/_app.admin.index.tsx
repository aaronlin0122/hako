import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { OverviewPage } from '@/features/admin/OverviewPage';

export const Route = createFileRoute('/_app/admin/')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/attention')),
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/jobs')),
    ]),
  component: OverviewPage,
});
