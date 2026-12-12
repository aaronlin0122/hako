import { Fragment } from 'react';

/**
 * Short facts in a line, 「電子書 · 410 KB · 昨天 08:58」. A narrow line wraps between facts, never inside one
 * that fits, so 「昨天」 and 「08:58」 stay together; empty facts are left out.
 */
function Facts({ items }: { items: (string | false | null | undefined)[] }) {
  const facts = items.filter((f): f is string => Boolean(f));
  return facts.map((f, i) => (
    <Fragment key={i}>
      <span className="inline-block">
        {f}
        {i < facts.length - 1 && ' ·'}
      </span>
      {i < facts.length - 1 && ' '}
    </Fragment>
  ));
}

export { Facts };
