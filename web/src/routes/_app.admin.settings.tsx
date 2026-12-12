import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import {
  backupQuery,
  ffmpegQuery,
  lifetimesQuery,
  locksQuery,
  networkQuery,
  tmdbQuery,
  updateQuery,
} from '@/features/admin/settingsQueries';
import { SettingsPage } from '@/features/admin/SettingsPage';

export const Route = createFileRoute('/_app/admin/settings')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/library')),
      context.queryClient.ensureQueryData(networkQuery),
      context.queryClient.ensureQueryData(locksQuery),
      context.queryClient.ensureQueryData(lifetimesQuery),
      context.queryClient.ensureQueryData(ffmpegQuery),
      context.queryClient.ensureQueryData(tmdbQuery),
      context.queryClient.ensureQueryData(backupQuery),
      context.queryClient.ensureQueryData(updateQuery),
    ]),
  component: SettingsPage,
});
