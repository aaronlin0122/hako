import { createFileRoute } from '@tanstack/react-router';
import { AccountLayout } from '@/features/account/AccountLayout';

export const Route = createFileRoute('/_app/account')({
  component: function Account() {
    const { user } = Route.useRouteContext();
    return <AccountLayout user={user} />;
  },
});
