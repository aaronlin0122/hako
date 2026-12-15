import { queryOptions, type QueryClient } from '@tanstack/react-query';
import { $api, api, isProblemCode, type User } from './client';
import { keepRecentHitsFor } from '@/features/search/recent';

/** Shared queries with options of their own; everything else uses $api at the call site. */

export const statusQuery = $api.queryOptions('get', '/system/status', undefined, { staleTime: 60_000 });

/** The admin's list of works: it looks at every episode's file, so not again on every visit. */
export const adminWorksQuery = $api.queryOptions('get', '/admin/anime/works', undefined, { staleTime: 30_000 });

let loadedVersion: string | undefined;

/**
 * The version of hako that served this page: the first version a status
 * answer named. A later answer that differs means hako was updated under
 * the open page.
 */
export function pageVersion(current: string): string {
  loadedVersion ??= current;
  return loadedVersion;
}

/** The logged-in user, or null when not logged in. Same key as $api's would be. */
/**
 * Takes in the account that just logged in. Whatever an earlier login in
 * this tab had loaded, another person's pages included, is dropped first.
 */
export function loggedInAs(queryClient: QueryClient, user: User) {
  queryClient.clear();
  keepRecentHitsFor(user.id);
  queryClient.setQueryData(meQuery.queryKey, user);
}

export const meQuery = queryOptions({
  queryKey: ['get', '/auth/me'] as const,
  queryFn: async ({ signal }): Promise<User | null> => {
    const { data, error, response } = await api.GET('/auth/me', { signal });
    if (response.status === 401) return null;
    if (error) throw error;
    return data;
  },
  staleTime: 5 * 60_000,
});

/** A background job, polled until it ends or is gone (removed with what it was for). */
export const jobQuery = (id: number) =>
  $api.queryOptions(
    'get',
    '/admin/jobs/{id}',
    { params: { path: { id } } },
    {
      refetchInterval: (q) =>
        q.state.data?.status === 'done' ||
        q.state.data?.status === 'failed' ||
        isProblemCode(q.state.error, 'job_not_found')
          ? false
          : 1000,
    },
  );

/**
 * Marks every query whose API path starts with one of prefixes as stale,
 * e.g. '/resources' for the whole resource area.
 */
export function invalidatePaths(queryClient: QueryClient, ...prefixes: string[]) {
  return queryClient.invalidateQueries({
    predicate: ({ queryKey: [, path] }) => typeof path === 'string' && prefixes.some((p) => path.startsWith(p)),
  });
}
