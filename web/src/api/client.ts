import createClient from 'openapi-fetch';
import type { components, paths } from './schema.gen';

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

/** Typed client for the Go API; types come from `vp run gen:api`. */
export const api = createClient<paths>({ baseUrl: '/api', credentials: 'same-origin' });

/** An error response from the API, with the server's human-readable detail. */
export class ApiError extends Error {
  readonly status: number;
  constructor(status: number, detail: string) {
    super(detail);
    this.status = status;
  }
}

type Result<T> = { data?: T; error?: unknown; response: Response };

/** Returns data or throws ApiError, so callers can use it with TanStack Query. */
export async function unwrap<T>(request: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await request;
  if (!response.ok) {
    const detail =
      typeof error === 'object' && error !== null && 'detail' in error && typeof error.detail === 'string'
        ? error.detail
        : `連線失敗（${response.status}）`;
    throw new ApiError(response.status, detail);
  }
  return data as T;
}

/** The message to show for any thrown error. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  return '連不上 hako，請確認它還在執行';
}
