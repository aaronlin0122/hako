import { createFileRoute } from '@tanstack/react-router';
import { SharePage } from '@/features/shares/SharePage';

export const Route = createFileRoute('/s/$token')({
  component: function Share() {
    const { token } = Route.useParams();
    return <SharePage token={token} />;
  },
});
