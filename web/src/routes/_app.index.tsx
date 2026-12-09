import { createFileRoute } from '@tanstack/react-router';
import { animeHomeQuery } from '@/api/queries';
import { HomePage } from '@/features/anime/HomePage';
import { canWatchAnime } from '@/features/auth/guard';

export const Route = createFileRoute('/_app/')({
  loader: async ({ context }) => {
    if (canWatchAnime(context.user)) await context.queryClient.ensureQueryData(animeHomeQuery);
  },
  component: function Home() {
    const { user } = Route.useRouteContext();
    if (!canWatchAnime(user)) {
      return (
        <main className="mx-auto max-w-[1240px] px-6 pt-16 md:px-12">
          <p className="text-fg-muted">你的帳號沒有開放看動漫。</p>
        </main>
      );
    }
    return <HomePage user={user} />;
  },
});
