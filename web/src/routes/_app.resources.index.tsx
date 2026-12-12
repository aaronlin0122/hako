import { createFileRoute } from '@tanstack/react-router';
import { oneOf, searchOf, text } from '@/lib/route-params';
import { ResourcesPage } from '@/features/resources/ResourcesPage';

export const Route = createFileRoute('/_app/resources/')({
  validateSearch: searchOf({
    category: oneOf('software', 'book', 'music', 'other'),
    q: text,
    sort: oneOf('newest', 'popular', 'title'),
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
