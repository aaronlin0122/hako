import { createFileRoute, redirect } from '@tanstack/react-router';
import { oneOf, searchOf } from '@/lib/route-params';
import { $api } from '@/api/client';
import { HomePage } from '@/features/anime/HomePage';
import { canUse, startPage } from '@/features/auth/guard';

const validateSearch = searchOf({ show: oneOf('unwatched', 'watching', 'done') });

export const Route = createFileRoute('/_app/anime')({
  validateSearch,
  beforeLoad: ({ context }) => {
    // Friends without the anime area start where they can go.
    if (!canUse(context.user, 'anime')) throw redirect({ to: startPage(context.user) });
  },
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/anime/home')),
  component: function Home() {
    const { user } = Route.useRouteContext();
    const { show } = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
      <HomePage
        user={user}
        show={show}
        onShow={(next) => void navigate({ search: { show: next }, replace: true, resetScroll: false })}
      />
    );
  },
});
