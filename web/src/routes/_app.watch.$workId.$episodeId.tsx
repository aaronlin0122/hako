import { createFileRoute, redirect } from '@tanstack/react-router';
import * as z from 'zod/mini';
import { $api } from '@/api/client';
import { idParam } from '@/lib/route-params';
import { PlayerPage } from '@/features/anime/PlayerPage';
import { canWatchAnime } from '@/features/auth/guard';

const episodeMissing = { status: 404, code: 'episode_not_found' };

export const Route = createFileRoute('/_app/watch/$workId/$episodeId')({
  params: {
    parse: (p) => ({ workId: idParam(p.workId), episodeId: idParam(p.episodeId) }),
    stringify: (p) => ({ workId: String(p.workId), episodeId: String(p.episodeId) }),
  },
  // t: the second to start at, for a link to a moment; 0 plays from the start.
  validateSearch: z.object({ t: z.optional(z.int().check(z.nonnegative())) }),
  beforeLoad: ({ context }) => {
    if (!canWatchAnime(context.user)) throw redirect({ to: '/' });
  },
  loader: async ({ context, params }) => {
    const work = await context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/anime/works/{id}', { params: { path: { id: params.workId } } }),
    );
    // An episode of another work, or of none, is missing as the server would say it.
    if (!work.episodes.some((e) => e.id === params.episodeId)) throw episodeMissing;
    return work;
  },
  component: function Watch() {
    const { workId, episodeId } = Route.useParams();
    const { t } = Route.useSearch();
    return <PlayerPage workId={workId} episodeId={episodeId} startAt={t} />;
  },
});
