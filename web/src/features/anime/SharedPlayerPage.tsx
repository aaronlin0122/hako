import { useQueryClient } from '@tanstack/react-query';
import { useMemo } from 'react';
import { $api, type WorkDetail } from '@/api/client';
import { Logo } from '@/components/ui/logo';
import { PlayerView, type PlayerSource } from './PlayerPage';

type SharedPlayerPageProps = { token: string; work: WorkDetail; episodeId: number; startAt?: number };

/** An episode watched through a share link: nobody's place is kept. */
export function SharedPlayerPage({ token, work, episodeId, startAt }: SharedPlayerPageProps) {
  const queryClient = useQueryClient();
  const playback = $api.useQuery('get', '/s/{token}/anime/episodes/{id}/playback', {
    params: { path: { token, id: episodeId } },
  });
  const source = useMemo<PlayerSource>(() => {
    const base = `/api/s/${encodeURIComponent(token)}`;
    return {
      episode: (id) => `${base}/anime/episodes/${id}`,
      fonts: `${base}/anime/fonts`,
      poster: work.hasPoster ? `${base}/cover` : undefined,
      watch: (id) => ({ to: '/s/$token/watch/$episodeId', params: { token, episodeId: id } }),
      back: { to: '/s/$token', params: { token } },
      moment: (id, t) => `${location.origin}/s/${encodeURIComponent(token)}/watch/${id}?t=${t}`,
      prefetch: (id) =>
        void queryClient.prefetchQuery(
          $api.queryOptions('get', '/s/{token}/anime/episodes/{id}/playback', { params: { path: { token, id } } }),
        ),
    };
  }, [token, work.hasPoster, queryClient]);
  return (
    <>
      <header className="px-5 pt-6 pb-4 md:px-10">
        <Logo />
      </header>
      <PlayerView work={work} episodeId={episodeId} startAt={startAt} playback={playback} source={source} />
    </>
  );
}
