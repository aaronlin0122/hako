import { createFileRoute } from '@tanstack/react-router';
import { searchOf, wholeNumber } from '@/lib/route-params';
import { $api } from '@/api/client';
import { WorksPage } from '@/features/admin/works/WorksPage';

export const Route = createFileRoute('/_app/admin/anime/')({
  // manage opens one work's dialog, as from its page.
  validateSearch: searchOf({ manage: wholeNumber(1) }),
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/anime/works')),
  component: function Works() {
    const { manage } = Route.useSearch();
    const navigate = Route.useNavigate();
    return <WorksPage manage={manage} onManaged={() => void navigate({ search: {}, replace: true })} />;
  },
});
