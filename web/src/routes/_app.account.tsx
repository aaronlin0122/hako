import { createFileRoute } from '@tanstack/react-router';
import { AccountPage, devicesQuery } from '@/features/account/AccountPage';
import { passkeysQuery } from '@/features/account/PasskeySection';
import { twoFactorQuery } from '@/features/account/TwoFactorSection';

export const Route = createFileRoute('/_app/account')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(devicesQuery),
      context.queryClient.ensureQueryData(passkeysQuery),
      context.queryClient.ensureQueryData(twoFactorQuery),
    ]),
  component: function Account() {
    const { user } = Route.useRouteContext();
    return <AccountPage user={user} />;
  },
});
