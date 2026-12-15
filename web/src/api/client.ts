import createClient from 'openapi-fetch';
import createQueryClient from 'openapi-react-query';
import type { components, paths } from './schema.gen';
import { m } from '@/paraglide/messages';

export type User = components['schemas']['User'];
export type AdminUser = components['schemas']['AdminUser'];
export type Invite = components['schemas']['Invite'];
export type Permissions = components['schemas']['Permissions'];
export type Role = components['schemas']['Role'];
export type WorkCard = components['schemas']['WorkCard'];
export type Shelf = components['schemas']['Shelf'];
export type ShelfWork = components['schemas']['ShelfWork'];
export type ContinueItem = components['schemas']['ContinueItem'];
export type HistoryItem = components['schemas']['HistoryItem'];
export type Episode = components['schemas']['Episode'];
export type WorkDetail = components['schemas']['WorkDetail'];
export type BangumiSubject = components['schemas']['BangumiSubject'];
export type PreviewFile = components['schemas']['PreviewFile'];
export type ImportPreview = components['schemas']['PreviewOutputBody'];
export type MangaImportPreview = components['schemas']['MangaPreviewOutputBody'];
export type Playback = components['schemas']['Playback'];
export type ResourceCard = components['schemas']['ResourceCard'];
export type ResourceDetail = components['schemas']['ResourceDetail'];
export type ResourceFile = components['schemas']['ResourceFile'];
export type ReviewItem = components['schemas']['ReviewItem'];
export type ShareLink = components['schemas']['ShareLink'];
export type ListedShareLink = components['schemas']['ListedShareLink'];
export type EpisodeSongs = components['schemas']['EpisodeSongs'];
export type Place = components['schemas']['Place'];
export type AudioTrack = components['schemas']['AudioTrack'];
export type SubtitleTrack = components['schemas']['SubtitleTrack'];
export type Failure = components['schemas']['Failure'];
export type TMDBImage = components['schemas']['TMDBImage'];
export type UpdateInfo = components['schemas']['Update'];
export type BackupInfo = components['schemas']['Backup'];
export type UnfinishedUpload = components['schemas']['UnfinishedUpload'];
export type AdminEpisodeFile = components['schemas']['AdminEpisodeFile'];
export type BackupCopy = components['schemas']['BackupCopy'];
export type Attention = components['schemas']['Attention'];
export type Job = components['schemas']['Job'];
export type AdminWork = components['schemas']['AdminWork'];
export type MangaCard = components['schemas']['MangaCard'];
export type AlbumDetail = components['schemas']['AlbumDetail'];
export type MusicTrack = components['schemas']['MusicTrack'];
export type MangaShelfItem = components['schemas']['MangaShelfItem'];
export type ReadingItem = components['schemas']['ReadingItem'];
export type MangaVolume = components['schemas']['MangaVolume'];
export type MangaDetail = components['schemas']['MangaDetail'];
export type MangaReader = components['schemas']['MangaReader'];
export type AdminManga = components['schemas']['AdminManga'];
export type BangumiBook = components['schemas']['BangumiBook'];
export type PreviewVolume = components['schemas']['PreviewVolume'];
export type Category = ResourceCard['category'];
export type FileEntry = components['schemas']['FileEntry'];
export type FileItem = components['schemas']['FileItem'];
export type TrashedFile = components['schemas']['TrashedFile'];

/** Typed fetch client for the Go API; types come from `vp run gen:api`. */
export const api = createClient<paths>({ baseUrl: '/api', credentials: 'same-origin' });

// Every failed response becomes problem JSON, even when something in between
// (a proxy) answered with plain text, so errors always carry a status. Only
// the server's own answers carry a code.
api.use({
  async onResponse({ response }) {
    if (response.ok || response.headers.get('Content-Type')?.includes('json')) return undefined;
    const body: Pick<ApiProblem, 'status'> = { status: response.status };
    return new Response(JSON.stringify(body), {
      status: response.status,
      headers: { 'Content-Type': 'application/problem+json' },
    });
  },
});

/** TanStack Query hooks and query options for every API operation, keyed by method, path and parameters. */
export const $api = createQueryClient(api);

/** What a failed request throws: the server's problem JSON. */
export type ApiProblem = components['schemas']['Problem'];

function isProblem(err: unknown): err is ApiProblem {
  return typeof err === 'object' && err !== null && 'status' in err && typeof err.status === 'number';
}

/** Whether err is the server's failure with code. */
export function isProblemCode(err: unknown, code: ApiProblem['code']): boolean {
  return isProblem(err) && err.code === code;
}

/** The HTTP status of a failed request; undefined when the server was not reached. */
export function errorStatus(err: unknown): number | undefined {
  return isProblem(err) ? err.status : undefined;
}

/** The message for a coded error from the server, in the reader's language. */
export function failureMessage(failure: Pick<Failure, 'code' | 'params'>): string {
  const message = m[`error_${failure.code}`] as (inputs: Record<string, unknown>) => string;
  return message(failure.params ?? {});
}

/**
 * Whether err is a request, or a page's code, that never reached the
 * server. Browsers throw a TypeError for that, but also for a plain fault
 * in the page ("undefined is not an object"): only the messages a failed
 * fetch or module load gives count (Chrome, Firefox, Safari).
 */
export function isUnreached(err: unknown): boolean {
  return (
    err instanceof TypeError &&
    /failed to fetch|networkerror|load failed|network connection|importing a module|dynamically imported/i.test(
      err.message,
    )
  );
}

/** The message to show for any thrown error. */
export function errorMessage(err: unknown): string {
  if (isProblem(err)) {
    return 'code' in err && err.code ? failureMessage(err) : m.api_connection_failed({ status: err.status });
  }
  if (isUnreached(err)) return m.api_unreachable();
  if (err instanceof Error) return err.message;
  return m.api_unreachable();
}
