import { createFileRoute, redirect } from '@tanstack/react-router';
import { searchOf, text } from '@/lib/route-params';
import { meQuery, statusQuery } from '@/api/queries';
import { LoginPage } from '@/features/auth/LoginPage';
import { safeRedirect } from '@/features/auth/redirect';

const validateSearch = searchOf({ redirect: text });

export const Route = createFileRoute('/login')({
  validateSearch,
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
