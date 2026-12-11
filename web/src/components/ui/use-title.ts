import { useEffect } from 'react';
import { m } from '@/paraglide/messages';

/**
 * Names the page in the browser tab and history, such as a work's title,
 * while the component is shown. Parts are joined most specific first.
 */
export function useTitle(...parts: (string | undefined)[]) {
  const title = parts.filter(Boolean).join(m.common_title_separator());
  useEffect(() => {
    if (!title) return;
    const before = document.title;
    document.title = m.common_page_title({ title });
    return () => {
      document.title = before;
    };
  }, [title]);
}
