import createClient from 'openapi-fetch';
import createQueryClient from 'openapi-react-query';
import type { components, paths } from './schema.gen';
import { m } from '@/paraglide/messages';

export type User = components['schemas']['User'];
export type AdminUser = components['schemas']['AdminUser'];
export type Invite = components['schemas']['Invite'];
export type Permissions = components['schemas']['Permissions'];
export type WorkCard = components['schemas']['WorkCard'];
export type ContinueItem = components['schemas']['ContinueItem'];
export type Episode = components['schemas']['Episode'];
export type BangumiSubject = components['schemas']['BangumiSubject'];
export type PreviewFile = components['schemas']['PreviewFile'];
export type Playback = components['schemas']['Playback'];
export type ResourceCard = components['schemas']['ResourceCard'];
export type ResourceDetail = components['schemas']['ResourceDetail'];
export type ResourceFile = components['schemas']['ResourceFile'];
export type ReviewItem = components['schemas']['ReviewItem'];
export type ShareLink = components['schemas']['ShareLink'];
export type Category = ResourceCard['category'];

/** Typed fetch client for the Go API; types come from `vp run gen:api`. */
export const api = createClient<paths>({ baseUrl: '/api', credentials: 'same-origin' });

// Every failed response becomes the API's problem JSON, even when something
// in between (a proxy, an unknown path) answered with plain text, so errors
// always carry a status and a detail.
api.use({
  async onResponse({ response }) {
    if (response.ok || response.headers.get('Content-Type')?.includes('json')) return undefined;
    const body: ApiProblem = {
      type: 'about:blank',
      status: response.status,
      detail: m.api_connection_failed({ status: response.status }),
    };
    return new Response(JSON.stringify(body), {
      status: response.status,
      headers: { 'Content-Type': 'application/problem+json' },
    });
  },
});

/** TanStack Query hooks and query options for every API operation, keyed by method, path and parameters. */
export const $api = createQueryClient(api);

/** What a failed request throws: the server's problem JSON. */
type ApiProblem = components['schemas']['ErrorModel'];

function isProblem(err: unknown): err is ApiProblem {
  return typeof err === 'object' && err !== null && 'status' in err && typeof err.status === 'number';
}

/** The HTTP status of a failed request; undefined when the server was not reached. */
export function errorStatus(err: unknown): number | undefined {
  return isProblem(err) ? err.status : undefined;
}

/** The message to show for any thrown error. */
export function errorMessage(err: unknown): string {
  if (isProblem(err) && err.detail) return err.detail;
  if (err instanceof Error && !(err instanceof TypeError)) return err.message;
  return m.api_unreachable();
}
