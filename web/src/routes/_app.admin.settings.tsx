import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { lifetimesQuery, locksQuery, networkQuery } from '@/features/admin/settingsQueries';
import { SettingsPage } from '@/features/admin/SettingsPage';

export const Route = createFileRoute('/_app/admin/settings')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/library')),
      context.queryClient.ensureQueryData(networkQuery),
      context.queryClient.ensureQueryData(locksQuery),
      context.queryClient.ensureQueryData(lifetimesQuery),
    ]),
  component: SettingsPage,
});
