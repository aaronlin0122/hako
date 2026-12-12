import { $api } from '@/api/client';

// The settings route's loader uses these; kept apart from the sections so they stay out of the first download.
// While a certificate is being requested, look again every few seconds.
export const networkQuery = $api.queryOptions('get', '/admin/network', undefined, {
  refetchInterval: (q) => {
    const n = q.state.data;
    return n?.host && !n.certExpires && !n.lastError && !n.listenError ? 3000 : false;
  },
});

export const locksQuery = $api.queryOptions('get', '/admin/login-locks');
export const lifetimesQuery = $api.queryOptions('get', '/admin/session-lifetimes');

export const tmdbQuery = $api.queryOptions('get', '/admin/tmdb');

// The server is unreachable for a moment during the restart; the last answer
// still says restarting, so it keeps looking.
export const updateQuery = $api.queryOptions('get', '/admin/update', undefined, {
  refetchInterval: (q) => {
    const state = q.state.data?.state;
    if (state === 'downloading' || state === 'restarting') return 1000;
    return state === 'waiting' ? 5000 : false;
  },
});

// While a download is under way or about to start, look again every second.
export const ffmpegQuery = $api.queryOptions('get', '/admin/ffmpeg', undefined, {
  refetchInterval: (q) => {
    const f = q.state.data;
    return f?.managed && (f.state === 'downloading' || f.state === 'missing') ? 1000 : false;
  },
});

// While a copy or the resource mirror runs, look again every few seconds.
export const backupQuery = $api.queryOptions('get', '/admin/backup', undefined, {
  refetchInterval: (q) => (q.state.data?.running || q.state.data?.resources.running ? 3000 : false),
});
