import { createFileRoute } from '@tanstack/react-router';
import { ProfilePage } from '@/features/account/ProfilePage';

export const Route = createFileRoute('/_app/account/')({
  component: function Profile() {
    const { user } = Route.useRouteContext();
    return <ProfilePage user={user} />;
  },
});
