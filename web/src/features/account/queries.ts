import { $api } from '@/api/client';

// Kept apart from the pages so the route's loader does not pull them into the first download.
export const devicesQuery = $api.queryOptions('get', '/auth/sessions');
export const passkeysQuery = $api.queryOptions('get', '/auth/passkeys');
export const twoFactorQuery = $api.queryOptions('get', '/auth/two-factor');
export const historyQuery = $api.queryOptions('get', '/anime/history');
export const mySharesQuery = $api.queryOptions('get', '/shares/mine');
