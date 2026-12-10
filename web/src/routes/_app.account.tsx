import { createFileRoute } from '@tanstack/react-router';
import { AccountPage, devicesQuery } from '@/features/account/AccountPage';

export const Route = createFileRoute('/_app/account')({
  loader: ({ context }) => context.queryClient.ensureQueryData(devicesQuery),
  component: function Account() {
    const { user } = Route.useRouteContext();
    return <AccountPage user={user} />;
  },
});
