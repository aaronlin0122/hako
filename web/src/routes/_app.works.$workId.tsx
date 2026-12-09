import { createFileRoute, redirect } from '@tanstack/react-router';
import { workQuery } from '@/api/queries';
import { WorkPage } from '@/features/anime/WorkPage';
import { canWatchAnime } from '@/features/auth/guard';

export const Route = createFileRoute('/_app/works/$workId')({
  params: { parse: (p) => ({ workId: Number(p.workId) }), stringify: (p) => ({ workId: String(p.workId) }) },
  beforeLoad: ({ context }) => {
    if (!canWatchAnime(context.user)) throw redirect({ to: '/' });
  },
  loader: ({ context, params }) => context.queryClient.ensureQueryData(workQuery(params.workId)),
  component: function Work() {
    const { workId } = Route.useParams();
    return <WorkPage workId={workId} />;
  },
});
