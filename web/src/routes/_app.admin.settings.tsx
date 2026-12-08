import { createFileRoute } from '@tanstack/react-router';
import { libraryQuery } from '@/api/queries';
import { SettingsPage } from '@/features/admin/SettingsPage';

export const Route = createFileRoute('/_app/admin/settings')({
  loader: ({ context }) => context.queryClient.ensureQueryData(libraryQuery),
  component: SettingsPage,
});
