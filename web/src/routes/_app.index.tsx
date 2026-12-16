import { createFileRoute, redirect } from '@tanstack/react-router';
import { startPage } from '@/features/auth/guard';
import { HomePage } from '@/features/home/HomePage';
import { homeQueries } from '@/features/home/queries';
import { searchOf, text } from '@/lib/route-params';

const validateSearch = searchOf({ dir: text });

export const Route = createFileRoute('/_app/')({
  validateSearch,
  beforeLoad: ({ context }) => {
    // Someone who may use none of the areas starts where they can go.
    if (startPage(context.user) !== '/') throw redirect({ to: startPage(context.user) });
  },
  loader: ({ context }) => {
    const q = homeQueries(context.user);
    return Promise.all([
      q.allowed.anime && context.queryClient.ensureQueryData(q.anime),
      q.allowed.manga && context.queryClient.ensureQueryData(q.manga),
      q.allowed.resources && context.queryClient.ensureQueryData(q.resources),
      q.allowed.music && context.queryClient.ensureQueryData(q.albums),
    ]);
  },
  component: function Home() {
    const { user } = Route.useRouteContext();
    const { dir } = Route.useSearch();
    return <HomePage user={user} dir={dir ?? ''} />;
  },
});
