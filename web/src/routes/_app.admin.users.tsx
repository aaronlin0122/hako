import { createFileRoute } from '@tanstack/react-router';
import { invitesQuery, usersQuery } from '@/api/queries';
import { UsersPage } from '@/features/admin/UsersPage';

export const Route = createFileRoute('/_app/admin/users')({
  loader: ({ context }) =>
    Promise.all([context.queryClient.ensureQueryData(usersQuery), context.queryClient.ensureQueryData(invitesQuery)]),
  component: UsersPage,
});
