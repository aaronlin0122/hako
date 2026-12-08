import { createFileRoute, redirect } from '@tanstack/react-router';
import { statusQuery } from '@/api/queries';
import { SetupPage } from '@/features/auth/SetupPage';

export const Route = createFileRoute('/setup')({
  beforeLoad: async ({ context }) => {
    const status = await context.queryClient.ensureQueryData(statusQuery);
    if (!status.setupRequired) throw redirect({ to: '/' });
    return { allowedHere: status.origin === 'loopback' };
  },
  component: function Setup() {
    const { allowedHere } = Route.useRouteContext();
    return <SetupPage allowedHere={allowedHere} />;
  },
});
