import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { HomePage } from '@/features/anime/HomePage';
import { canWatchAnime } from '@/features/auth/guard';

export const Route = createFileRoute('/_app/')({
  beforeLoad: ({ context }) => {
    // Friends without the anime area start in the resource area.
    if (!canWatchAnime(context.user)) throw redirect({ to: '/resources' });
  },
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/anime/home')),
  component: function Home() {
    const { user } = Route.useRouteContext();
    return <HomePage user={user} />;
  },
});
