import { HIDDEN_KEY, PICTURES_KEY, READING_KEY } from '@/features/resources/reading';
import { LISTENING_KEY } from '@/features/resources/listening';
import { SEEN_KEY, SINCE_KEY } from '@/features/resources/seen';
import { RECENT_KEY } from '@/features/search/recent';

// What this browser keeps of one person: recent searches, where they are in
// books, pictures and recordings, what they hid, when they last looked.
// Settings of the device (theme, text size, reader layout) are not theirs.
const PERSONAL = [RECENT_KEY, READING_KEY, HIDDEN_KEY, PICTURES_KEY, LISTENING_KEY, SEEN_KEY];
// Whose they are: a login that ran out, or was ended elsewhere, leaves them.
// Named when it kept only recent searches.
const OWNER = 'hako.search.recent.user';

function forget() {
  for (const key of PERSONAL) localStorage.removeItem(key);
  sessionStorage.removeItem(SINCE_KEY);
}

/**
 * Keeps what this browser holds of a person only for them: someone else
 * logging in starts without it, titles they may not see included.
 */
export function keepPersonalFor(userId: number) {
  try {
    if (localStorage.getItem(OWNER) === String(userId)) return;
    forget();
    localStorage.setItem(OWNER, String(userId));
  } catch {
    // Storage off: nothing was kept.
  }
}

/** Forgets what this browser holds of the person logging out of it. */
export function forgetPersonal() {
  try {
    forget();
  } catch {
    // Nothing kept to forget.
  }
}
