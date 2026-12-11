import { createFileRoute, redirect } from '@tanstack/react-router';
import * as z from 'zod/mini';
import { $api } from '@/api/client';
import { PlayerPage } from '@/features/anime/PlayerPage';
import { canWatchAnime, requireLogin } from '@/features/auth/guard';

export const Route = createFileRoute('/watch/$workId/$episodeId')({
  params: {
    parse: (p) => ({ workId: Number(p.workId), episodeId: Number(p.episodeId) }),
    stringify: (p) => ({ workId: String(p.workId), episodeId: String(p.episodeId) }),
  },
  validateSearch: z.object({ from: z.optional(z.literal('start')) }),
  beforeLoad: async ({ context, location }) => {
    const { user } = await requireLogin(context.queryClient, location.href);
    if (!canWatchAnime(user)) throw redirect({ to: '/' });
  },
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/anime/works/{id}', { params: { path: { id: params.workId } } }),
    ),
  component: function Watch() {
    const { workId, episodeId } = Route.useParams();
    const { from } = Route.useSearch();
    return <PlayerPage workId={workId} episodeId={episodeId} fromStart={from === 'start'} />;
  },
});
