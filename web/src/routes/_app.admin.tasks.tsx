import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { TasksPage } from '@/features/admin/TasksPage';

export const Route = createFileRoute('/_app/admin/tasks')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/attention')),
      context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/jobs')),
    ]),
  component: TasksPage,
});
