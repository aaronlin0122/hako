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
