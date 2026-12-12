import { createFileRoute } from '@tanstack/react-router';
import { AccountPage } from '@/features/account/AccountPage';
import { devicesQuery, historyQuery, passkeysQuery, twoFactorQuery } from '@/features/account/queries';
import { canUse } from '@/features/auth/guard';

export const Route = createFileRoute('/_app/account')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(devicesQuery),
      context.queryClient.ensureQueryData(passkeysQuery),
      context.queryClient.ensureQueryData(twoFactorQuery),
      canUse(context.user, 'anime') && context.queryClient.ensureQueryData(historyQuery),
    ]),
  component: function Account() {
    const { user } = Route.useRouteContext();
    return <AccountPage user={user} />;
  },
});
