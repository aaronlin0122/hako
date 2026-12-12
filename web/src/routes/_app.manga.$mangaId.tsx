import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { idParam } from '@/lib/route-params';
import { canUse, startPage } from '@/features/auth/guard';
import { SeriesPage } from '@/features/manga/SeriesPage';

export const Route = createFileRoute('/_app/manga/$mangaId')({
  params: { parse: (p) => ({ mangaId: idParam(p.mangaId) }), stringify: (p) => ({ mangaId: String(p.mangaId) }) },
  beforeLoad: ({ context }) => {
    if (!canUse(context.user, 'manga')) throw redirect({ to: startPage(context.user) });
  },
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/manga/series/{id}', { params: { path: { id: params.mangaId } } }),
    ),
  component: function Series() {
    const { mangaId } = Route.useParams();
    const { user, origin } = Route.useRouteContext();
    return <SeriesPage key={mangaId} mangaId={mangaId} canEdit={user.role === 'admin' && origin !== 'public'} />;
  },
});
