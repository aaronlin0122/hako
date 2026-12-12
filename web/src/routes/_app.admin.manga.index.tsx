import { createFileRoute } from '@tanstack/react-router';
import { searchOf, wholeNumber } from '@/lib/route-params';
import { $api } from '@/api/client';
import { MangaListPage } from '@/features/admin/manga/MangaListPage';

export const Route = createFileRoute('/_app/admin/manga/')({
  // manage opens one series' dialog, as from its page.
  validateSearch: searchOf({ manage: wholeNumber(1) }),
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/manga')),
  component: function Manga() {
    const { manage } = Route.useSearch();
    const navigate = Route.useNavigate();
    return <MangaListPage manage={manage} onManaged={() => void navigate({ search: {}, replace: true })} />;
  },
});
