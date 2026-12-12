import { createFileRoute } from '@tanstack/react-router';
import { oneOf, searchOf, wholeNumber } from '@/lib/route-params';
import { $api } from '@/api/client';
import { ActivityPage } from '@/features/admin/ActivityPage';

export const Route = createFileRoute('/_app/admin/activity')({
  validateSearch: searchOf({
    group: oneOf('logins', 'accounts', 'media', 'resources'),
    user: wholeNumber(1),
  }),
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/users')),
  component: function Activity() {
    const { group, user } = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
      <ActivityPage
        group={group}
        user={user}
        onFilter={(next) => void navigate({ search: (prev) => ({ ...prev, ...next }), replace: true })}
      />
    );
  },
});
