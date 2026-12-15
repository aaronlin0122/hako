import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { canUse, startPage } from '@/features/auth/guard';
import { MusicHomePage } from '@/features/music/MusicHomePage';

export const Route = createFileRoute('/_app/music/')({
  beforeLoad: ({ context }) => {
    if (!canUse(context.user, 'music')) throw redirect({ to: startPage(context.user) });
  },
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData($api.queryOptions('get', '/music/albums')),
      context.queryClient.ensureQueryData($api.queryOptions('get', '/music/playlists')),
    ]),
  component: function Music() {
    const { user } = Route.useRouteContext();
    return <MusicHomePage user={user} />;
  },
});
