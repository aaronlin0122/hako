import { createFileRoute, redirect } from '@tanstack/react-router';
import { NewResourcePage } from '@/features/resources/NewResourcePage';

export const Route = createFileRoute('/_app/resources/new')({
  beforeLoad: ({ context }) => {
    if (context.user.role !== 'admin' && !context.user.canUpload) throw redirect({ to: '/resources' });
  },
  component: function NewResource() {
    const { user } = Route.useRouteContext();
    return <NewResourcePage user={user} />;
  },
});
