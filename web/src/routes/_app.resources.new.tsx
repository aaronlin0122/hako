import { createFileRoute, redirect } from '@tanstack/react-router';
import { canUpload } from '@/features/auth/guard';
import { NewResourcePage } from '@/features/resources/NewResourcePage';

export const Route = createFileRoute('/_app/resources/new')({
  beforeLoad: ({ context }) => {
    if (!canUpload(context.user)) throw redirect({ to: '/resources' });
  },
  component: function NewResource() {
    const { user } = Route.useRouteContext();
    return <NewResourcePage user={user} />;
  },
});
