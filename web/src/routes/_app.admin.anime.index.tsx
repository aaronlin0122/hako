import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { WorksPage } from '@/features/admin/works/WorksPage';

export const Route = createFileRoute('/_app/admin/anime/')({
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/anime/works')),
  component: WorksPage,
});
