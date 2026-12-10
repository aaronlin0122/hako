import { createFileRoute } from '@tanstack/react-router';
import { z } from 'zod';
import { $api } from '@/api/client';
import { ActivityPage } from '@/features/admin/ActivityPage';

export const Route = createFileRoute('/_app/admin/activity')({
  validateSearch: z.object({
    group: z.enum(['logins', 'accounts', 'media', 'resources']).optional(),
    user: z.number().int().positive().optional(),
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
