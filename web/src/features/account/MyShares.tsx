import { useSuspenseQuery } from '@tanstack/react-query';
import { ShareTable } from '@/features/shares/ShareTable';
import { pageTitle } from '@/components/ui/headings';
import { m } from '@/paraglide/messages';
import { mySharesQuery } from './queries';

/** The share links the viewer made that still work, to copy again or stop. */
export function MyShares() {
  const { data: links } = useSuspenseQuery(mySharesQuery);
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h1 className={pageTitle}>{m.my_shares_title()}</h1>
        <p className="text-subtle-foreground">{m.my_shares_intro()}</p>
      </div>
      {links.length === 0 ? (
        <p className="text-muted-foreground">{m.my_shares_none()}</p>
      ) : (
        <ShareTable links={links} showCreator={false} />
      )}
    </section>
  );
}
