export const SEEN_KEY = 'hako.resources.seen';
export const SINCE_KEY = 'hako.resources.since';

/**
 * When the card wall was last looked at before this visit, as milliseconds,
 * or undefined the first time: what came after it is new. The time is kept
 * for the whole browser session, so coming back to the wall does not take
 * the marks away; the next session counts from this one.
 */
export function newSince(now = Date.now()): number | undefined {
  try {
    const kept = sessionStorage.getItem(SINCE_KEY);
    const since = kept ?? localStorage.getItem(SEEN_KEY) ?? '';
    if (kept === null) sessionStorage.setItem(SINCE_KEY, since);
    localStorage.setItem(SEEN_KEY, String(now));
    return Number(since) || undefined;
  } catch {
    // Storage off (a private window): nothing is marked.
    return undefined;
  }
}
