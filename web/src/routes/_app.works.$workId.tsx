import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { idParam } from '@/lib/route-params';
import { WorkPage } from '@/features/anime/WorkPage';
import { canWatchAnime } from '@/features/auth/guard';

export const Route = createFileRoute('/_app/works/$workId')({
  params: { parse: (p) => ({ workId: idParam(p.workId) }), stringify: (p) => ({ workId: String(p.workId) }) },
  beforeLoad: ({ context }) => {
    if (!canWatchAnime(context.user)) throw redirect({ to: '/' });
  },
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/anime/works/{id}', { params: { path: { id: params.workId } } }),
    ),
  component: function Work() {
    const { workId } = Route.useParams();
    const { user, origin } = Route.useRouteContext();
    // A page per work: going from one to another starts its state afresh.
    return <WorkPage key={workId} workId={workId} canEdit={user.role === 'admin' && origin !== 'public'} />;
  },
});
