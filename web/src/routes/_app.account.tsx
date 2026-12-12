import { createFileRoute } from '@tanstack/react-router';
import { AccountPage } from '@/features/account/AccountPage';
import { devicesQuery, historyQuery, passkeysQuery, twoFactorQuery } from '@/features/account/queries';
import { canWatchAnime } from '@/features/auth/guard';

export const Route = createFileRoute('/_app/account')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(devicesQuery),
      context.queryClient.ensureQueryData(passkeysQuery),
      context.queryClient.ensureQueryData(twoFactorQuery),
      canWatchAnime(context.user) && context.queryClient.ensureQueryData(historyQuery),
    ]),
  component: function Account() {
    const { user } = Route.useRouteContext();
    return <AccountPage user={user} />;
  },
});
