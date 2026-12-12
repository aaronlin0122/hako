import { Fragment } from 'react';
import { m } from '@/paraglide/messages';

/**
 * Short facts in a line, 「電子書 · 410 KB · 昨天 08:58」. A narrow line wraps between facts, never inside one
 * that fits (one too long for the line wraps inside itself), so 「昨天」 and 「08:58」 stay together; empty facts are left out.
 */
function Facts({ items }: { items: (string | false | null | undefined)[] }) {
  const facts = items.filter((f): f is string => Boolean(f));
  // The dot keeps to the fact before it; the line may break after it.
  const separator = `\u00a0${m.common_title_separator().trim()}`;
  return facts.map((f, i) => (
    <Fragment key={i}>
      <span className="inline-block max-w-full wrap-break-word">
        {f}
        {i < facts.length - 1 && separator}
      </span>
      {i < facts.length - 1 && ' '}
    </Fragment>
  ));
}

export { Facts };
