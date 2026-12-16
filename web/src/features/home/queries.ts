import { $api, type User } from '@/api/client';
import { canUse } from '@/features/auth/guard';

/** What the home page reads, the same for its loader and for the page. */
export function homeQueries(user: User) {
  return {
    anime: $api.queryOptions('get', '/anime/home'),
    manga: $api.queryOptions('get', '/manga/home'),
    resources: $api.queryOptions('get', '/resources', { params: { query: { sort: 'newest' } } }),
    albums: $api.queryOptions('get', '/music/albums'),
    allowed: {
      anime: canUse(user, 'anime'),
      manga: canUse(user, 'manga'),
      resources: canUse(user, 'resources'),
      music: canUse(user, 'music'),
    },
  };
}
