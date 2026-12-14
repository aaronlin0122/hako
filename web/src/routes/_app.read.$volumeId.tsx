import { createFileRoute, redirect } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { idParam } from '@/lib/route-params';
import { canUse, startPage } from '@/features/auth/guard';
import { ReaderPage } from '@/features/manga/reader/ReaderPage';

export const Route = createFileRoute('/_app/read/$volumeId')({
  params: { parse: (p) => ({ volumeId: idParam(p.volumeId) }), stringify: (p) => ({ volumeId: String(p.volumeId) }) },
  beforeLoad: ({ context }) => {
    if (!canUse(context.user, 'manga')) throw redirect({ to: startPage(context.user) });
  },
  // Always afresh: the reader opens at the saved place, which reading
  // elsewhere, or a moment ago, may have moved.
  loader: ({ context, params }) =>
    context.queryClient.fetchQuery({
      ...$api.queryOptions('get', '/manga/volumes/{id}', { params: { path: { id: params.volumeId } } }),
      staleTime: 0,
    }),
  component: function Read() {
    const { volumeId } = Route.useParams();
    // A volume afresh each time: its page, its spreads, its saved place.
    return <ReaderPage key={volumeId} volumeId={volumeId} />;
  },
});
