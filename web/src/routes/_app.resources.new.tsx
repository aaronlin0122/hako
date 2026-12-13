import { createFileRoute, redirect } from '@tanstack/react-router';
import type { User } from '@/api/client';
import { canUpload } from '@/features/auth/guard';
import { oneOf, searchOf } from '@/lib/route-params';
import { NewResourcePage } from '@/features/resources/NewResourcePage';

export const Route = createFileRoute('/_app/resources/new')({
  // manga=1: manga for the admin to add to the manga area.
  validateSearch: searchOf({ manga: oneOf('1') }),
  // Typed by hand: inferred, the context leaves useSearch below untyped.
  beforeLoad: ({ context }: { context: { user: User } }) => {
    if (!canUpload(context.user)) throw redirect({ to: '/resources' });
  },
  component: function NewResource() {
    const { user, origin } = Route.useRouteContext();
    const { manga } = Route.useSearch();
    return (
      <NewResourcePage
        key={manga}
        user={user}
        manga={manga === '1'}
        onServer={user.role === 'admin' && origin !== 'public'}
      />
    );
  },
});
