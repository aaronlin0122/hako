import { createFileRoute, redirect } from '@tanstack/react-router';
import * as z from 'zod/mini';
import { meQuery, statusQuery } from '@/api/queries';
import { LoginPage } from '@/features/auth/LoginPage';
import { safeRedirect } from '@/features/auth/redirect';

export const Route = createFileRoute('/login')({
  validateSearch: z.object({ redirect: z.optional(z.string()) }),
  beforeLoad: async ({ context, search }) => {
    const status = await context.queryClient.ensureQueryData(statusQuery);
    if (status.setupRequired) throw redirect({ to: '/setup' });
    const me = await context.queryClient.ensureQueryData(meQuery);
    if (me) throw redirect({ href: safeRedirect(search.redirect) });
  },
  component: function Login() {
    const { redirect } = Route.useSearch();
    return <LoginPage redirect={redirect} />;
  },
});
