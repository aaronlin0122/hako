import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { UsersPage } from '@/features/admin/UsersPage';

export const Route = createFileRoute('/_app/admin/users')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/users')),
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/invites')),
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/roles')),
    ]),
  component: UsersPage,
});
