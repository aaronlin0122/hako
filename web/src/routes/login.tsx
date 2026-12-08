import { createFileRoute, redirect } from '@tanstack/react-router';
import { z } from 'zod';
import { meQuery, statusQuery } from '@/api/queries';
import { LoginPage } from '@/features/auth/LoginPage';
import { safeRedirect } from '@/features/auth/schemas';

export const Route = createFileRoute('/login')({
  validateSearch: z.object({ redirect: z.string().optional() }),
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
