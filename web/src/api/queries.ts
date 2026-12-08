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
