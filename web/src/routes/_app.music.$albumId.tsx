import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { idParam } from '@/lib/route-params';
import { canUse, startPage } from '@/features/auth/guard';
import { AlbumPage } from '@/features/music/AlbumPage';

export const Route = createFileRoute('/_app/music/$albumId')({
  params: { parse: (p) => ({ albumId: idParam(p.albumId) }), stringify: (p) => ({ albumId: String(p.albumId) }) },
  beforeLoad: ({ context }) => {
    if (!canUse(context.user, 'music')) throw redirect({ to: startPage(context.user) });
  },
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/music/albums/{id}', { params: { path: { id: params.albumId } } }),
    ),
  component: function Album() {
    const { albumId } = Route.useParams();
    return <AlbumPage key={albumId} albumId={albumId} />;
  },
});
