import { createFileRoute, redirect } from '@tanstack/react-router';
import type { User } from '@/api/client';
import { canUse, startPage } from '@/features/auth/guard';
import { oneOf, searchOf, text } from '@/lib/route-params';
import { ResourcesPage } from '@/features/resources/ResourcesPage';

export const Route = createFileRoute('/_app/resources/')({
  validateSearch: searchOf({
    category: oneOf('software', 'book', 'music', 'other', 'anime', 'manga'),
    q: text,
    sort: oneOf('newest', 'popular', 'title'),
  }),
  // Typed by hand: inferred, the context leaves useSearch below untyped.
  beforeLoad: ({ context }: { context: { user: User } }) => {
    if (!canUse(context.user, 'resources')) throw redirect({ to: startPage(context.user) });
  },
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
