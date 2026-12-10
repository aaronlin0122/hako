import { createFileRoute } from '@tanstack/react-router';
import { ResetPage } from '@/features/auth/ResetPage';

export const Route = createFileRoute('/reset/$token')({
  component: function Reset() {
    const { token } = Route.useParams();
    return <ResetPage token={token} />;
  },
});
