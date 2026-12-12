import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { canUse, startPage } from '@/features/auth/guard';
import { MangaHomePage } from '@/features/manga/MangaHomePage';

export const Route = createFileRoute('/_app/manga/')({
  beforeLoad: ({ context }) => {
    if (!canUse(context.user, 'manga')) throw redirect({ to: startPage(context.user) });
  },
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/manga/home')),
  component: function Manga() {
    const { user } = Route.useRouteContext();
    return <MangaHomePage user={user} />;
  },
});
