import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { MinePage } from '@/features/resources/MinePage';

export const Route = createFileRoute('/_app/resources/mine')({
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/resources/mine')),
  component: function Mine() {
    const { user } = Route.useRouteContext();
    return <MinePage user={user} />;
  },
});
