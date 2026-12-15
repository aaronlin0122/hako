import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { RolesPage } from '@/features/admin/RolesPage';

export const Route = createFileRoute('/_app/admin/roles')({
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/roles')),
  component: RolesPage,
});
