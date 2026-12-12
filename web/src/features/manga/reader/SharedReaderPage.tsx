import { useMemo } from 'react';
import { $api } from '@/api/client';
import { Reader, type ReaderSource } from './ReaderPage';

/** A volume read through a share link: nobody's place is kept. */
export function SharedReaderPage({ token, volumeId }: { token: string; volumeId: number }) {
  const { data: v } = $api.useSuspenseQuery('get', '/s/{token}/manga/volumes/{volumeId}', {
    params: { path: { token, volumeId } },
  });
  const source = useMemo<ReaderSource>(() => {
    const base = `/api/s/${encodeURIComponent(token)}/manga/volumes/${v.id}`;
    return {
      page: (i) => `${base}/pages/${i}?v=${v.pageVersion}`,
      download: `${base}/download`,
      back: { to: '/s/$token', params: { token } },
      volume: (id) => ({ to: '/s/$token/read/$volumeId', params: { token, volumeId: id } }),
    };
  }, [token, v]);
  return <Reader reader={{ ...v, page: 0, finished: false }} source={source} />;
}
