import { queryOptions } from '@tanstack/react-query';
import { ApiError, api, unwrap, type User } from './client';

export const statusQuery = queryOptions({
  queryKey: ['system', 'status'],
  queryFn: () => unwrap(api.GET('/system/status')),
  staleTime: 60_000,
});

/** The logged-in user, or null when not logged in. */
export const meQuery = queryOptions({
  queryKey: ['auth', 'me'],
  queryFn: async (): Promise<User | null> => {
    try {
      return await unwrap(api.GET('/auth/me'));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) return null;
      throw err;
    }
  },
  staleTime: 5 * 60_000,
});

export const usersQuery = queryOptions({
  queryKey: ['admin', 'users'],
  queryFn: () => unwrap(api.GET('/admin/users')),
});

export const invitesQuery = queryOptions({
  queryKey: ['admin', 'invites'],
  queryFn: () => unwrap(api.GET('/admin/invites')),
});

export const libraryQuery = queryOptions({
  queryKey: ['admin', 'library'],
  queryFn: () => unwrap(api.GET('/admin/library')),
});

export const inviteQuery = (token: string) =>
  queryOptions({
    queryKey: ['invite', token],
    queryFn: () => unwrap(api.GET('/invites/{token}', { params: { path: { token } } })),
    retry: false,
  });

export const animeHomeQuery = queryOptions({
  queryKey: ['anime', 'home'],
  queryFn: () => unwrap(api.GET('/anime/home')),
});

export const workQuery = (id: number) =>
  queryOptions({
    queryKey: ['anime', 'work', id],
    queryFn: () => unwrap(api.GET('/anime/works/{id}', { params: { path: { id } } })),
  });

export const bangumiSearchQuery = (q: string) =>
  queryOptions({
    queryKey: ['admin', 'bangumi', q],
    queryFn: () => unwrap(api.GET('/admin/anime/search', { params: { query: { q } } })),
    enabled: q.length > 0,
    staleTime: 5 * 60_000,
  });

export const jobQuery = (id: number) =>
  queryOptions({
    queryKey: ['admin', 'job', id],
    queryFn: () => unwrap(api.GET('/admin/jobs/{id}', { params: { path: { id } } })),
    refetchInterval: (q) => (q.state.data?.status === 'done' || q.state.data?.status === 'failed' ? false : 1000),
  });

export const playbackQuery = (episodeId: number) =>
  queryOptions({
    queryKey: ['anime', 'playback', episodeId],
    queryFn: () => unwrap(api.GET('/anime/episodes/{id}/playback', { params: { path: { id: episodeId } } })),
    retry: false,
  });
