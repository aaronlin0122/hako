import { createFileRoute } from '@tanstack/react-router';
import { HomePage } from '@/features/library/HomePage';

export const Route = createFileRoute('/_app/')({
  component: function Home() {
    const { user } = Route.useRouteContext();
    return <HomePage user={user} />;
  },
});
