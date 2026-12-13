import { createFileRoute, redirect } from '@tanstack/react-router';
import { historyQuery } from '@/features/account/queries';
import { WatchHistory } from '@/features/anime/WatchHistory';
import { canUse } from '@/features/auth/guard';

export const Route = createFileRoute('/_app/account/history')({
  beforeLoad: ({ context }) => {
    if (!canUse(context.user, 'anime')) throw redirect({ to: '/account' });
  },
  loader: ({ context }) => context.queryClient.ensureQueryData(historyQuery),
  component: WatchHistory,
});
