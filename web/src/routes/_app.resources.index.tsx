import { createFileRoute } from '@tanstack/react-router';
import * as z from 'zod/mini';
import { ResourcesPage } from '@/features/resources/ResourcesPage';

export const Route = createFileRoute('/_app/resources/')({
  validateSearch: z.object({
    category: z.optional(z.enum(['software', 'book', 'music', 'other'])),
    q: z.optional(z.string()),
    sort: z.optional(z.enum(['newest', 'popular', 'title'])),
  }),
  component: function Resources() {
    const { user } = Route.useRouteContext();
    const { category, q, sort } = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
      <ResourcesPage
        user={user}
        category={category}
        q={q ?? ''}
        sort={sort ?? 'newest'}
        onSearch={(next) =>
          void navigate({
            search: (prev) => {
              const merged = { ...prev, ...next };
              return {
                category: merged.category,
                q: merged.q || undefined,
                sort: merged.sort === 'newest' ? undefined : merged.sort,
              };
            },
            replace: true,
          })
        }
      />
    );
  },
});
