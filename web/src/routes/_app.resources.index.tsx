import { createFileRoute } from '@tanstack/react-router';
import { z } from 'zod';
import { ResourcesPage } from '@/features/resources/ResourcesPage';

export const Route = createFileRoute('/_app/resources/')({
  validateSearch: z.object({
    category: z.enum(['software', 'book', 'music', 'other']).optional(),
    q: z.string().optional(),
  }),
  component: function Resources() {
    const { user } = Route.useRouteContext();
    const { category, q } = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
      <ResourcesPage
        user={user}
        category={category}
        q={q ?? ''}
        onSearch={(next) =>
          void navigate({
            search: (prev) => {
              const merged = { ...prev, ...next };
              return { category: merged.category, q: merged.q || undefined };
            },
            replace: true,
          })
        }
      />
    );
  },
});
