import { createFileRoute, redirect } from '@tanstack/react-router';
import type { ApiProblem } from '@/api/client';
import { AdminLayout } from '@/features/admin/AdminLayout';

export const Route = createFileRoute('/_app/admin')({
  beforeLoad: ({ context }) => {
    if (context.user.role !== 'admin') throw redirect({ to: '/' });
    // At home, under a name a site elsewhere could also use: say how to open it.
    if (context.foreignName) throw { status: 403, code: 'admin_host' } satisfies ApiProblem;
    if (context.origin === 'public') throw redirect({ to: '/' });
  },
  component: AdminLayout,
});
