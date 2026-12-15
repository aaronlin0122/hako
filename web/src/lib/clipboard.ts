import { useCallback, useEffect, useState } from 'react';
import { m } from '@/paraglide/messages';

/**
 * Copies text. The Clipboard API exists only on HTTPS and on this computer,
 * so on the home network (http://192.168.…) the selection is copied
 * instead, from a hidden field inside the open dialog: outside a modal
 * dialog the page is inert and nothing could be selected.
 */
async function copyText(text: string): Promise<void> {
  if (window.isSecureContext && navigator.clipboard) {
    await navigator.clipboard.writeText(text);
    return;
  }
  const before = document.activeElement;
  const field = document.createElement('textarea');
  field.value = text;
  field.style.position = 'fixed';
  // Pinned where it is seen, so focusing it scrolls nothing; 16px, so iOS
  // does not zoom in on it.
  field.style.top = '0';
  field.style.left = '0';
  field.style.fontSize = '16px';
  field.style.opacity = '0';
  const host = before?.closest('[role="dialog"], dialog') ?? document.body;
  host.append(field);
  // iOS selects nothing in a read-only field, nor with select() alone; read
  // only once selected, so no keyboard comes up.
  field.select();
  field.setSelectionRange(0, text.length);
  field.readOnly = true;
  // execCommand is the only way left without the Clipboard API.
  const ok = document.execCommand('copy');
  field.remove();
  // Selecting moved focus to the field: give it back to the button pressed.
  if (before instanceof HTMLElement) before.focus({ preventScroll: true });
  if (!ok) throw new Error('copy refused');
}

/** Whether the last copy worked, for a moment after it; undefined before one. */
type CopyState = 'copied' | 'failed' | undefined;

/** How long "copied" or "failed" shows on the button. */
const shownFor = 2000;

/** Copies on demand, and says for a moment whether it worked. */
export function useCopy(): { state: CopyState; copy: (text: string) => void; reset: () => void } {
  const [state, setState] = useState<CopyState>();
  useEffect(() => {
    if (!state) return;
    const timer = window.setTimeout(() => setState(undefined), shownFor);
    return () => window.clearTimeout(timer);
  }, [state]);
  const copy = useCallback((text: string) => {
    copyText(text).then(
      () => setState('copied'),
      () => setState('failed'),
    );
  }, []);
  const reset = useCallback(() => setState(undefined), []);
  return { state, copy, reset };
}

/** A copy button's words: copied, failed, or what it copies. */
export function copyLabel(state: CopyState, idle: string): string {
  return state === 'copied' ? m.common_copied() : state === 'failed' ? m.common_copy_failed() : idle;
}
