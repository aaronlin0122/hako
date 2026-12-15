import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { idParam } from '@/lib/route-params';
import { canUse, startPage } from '@/features/auth/guard';
import { PlaylistPage } from '@/features/music/PlaylistPage';

export const Route = createFileRoute('/_app/music/playlists/$playlistId')({
  params: {
    parse: (p) => ({ playlistId: idParam(p.playlistId) }),
    stringify: (p) => ({ playlistId: String(p.playlistId) }),
  },
  beforeLoad: ({ context }) => {
    if (!canUse(context.user, 'music')) throw redirect({ to: startPage(context.user) });
  },
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/music/playlists/{id}', { params: { path: { id: params.playlistId } } }),
    ),
  component: function Playlist() {
    const { playlistId } = Route.useParams();
    const { user } = Route.useRouteContext();
    return (
      <PlaylistPage
        key={playlistId}
        playlistId={playlistId}
        download={user.role === 'admin' || user.permissions.music === 'download'}
      />
    );
  },
});
