import { createFileRoute, redirect } from '@tanstack/react-router';
import { AdminLayout } from '@/features/admin/AdminLayout';

export const Route = createFileRoute('/_app/admin')({
  beforeLoad: ({ context }) => {
    if (context.user.role !== 'admin' || context.origin === 'public') throw redirect({ to: '/' });
  },
  component: AdminLayout,
});
