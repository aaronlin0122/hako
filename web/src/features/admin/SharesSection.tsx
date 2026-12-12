import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Facts } from '@/components/ui/facts';
import { shareUse } from '@/features/resources/ShareDialog';
import { formatDate } from '@/lib/format';
import { m } from '@/paraglide/messages';

/** Every public share link still working, with a way to stop each. */
export function SharesSection() {
  const links = $api.useQuery('get', '/admin/shares');
  const queryClient = useQueryClient();
  const revoke = $api.useMutation('delete', '/shares/{id}', {
    onSettled: () => invalidatePaths(queryClient, '/admin/shares', '/resources'),
  });
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-xl font-semibold">{m.settings_shares_title()}</h2>
      <p className="text-muted-foreground">{m.settings_shares_hint()}</p>
      {links.data &&
        (links.data.length === 0 ? (
          <p className="text-muted-foreground">{m.settings_shares_none()}</p>
        ) : (
          <ul className="flex flex-col">
            {links.data.map((l) => (
              <li key={l.id} className="flex items-center gap-3 border-b border-border-soft py-2.5 last:border-b-0">
                <div className="flex min-w-0 flex-1 flex-col">
                  <Link
                    to="/resources/$id"
                    params={{ id: l.resourceId }}
                    className="truncate font-medium hover:text-foreground"
                  >
                    {l.title || m.settings_shares_no_title()}
                  </Link>
                  <span className="text-sm text-muted-foreground">
                    <Facts
                      items={[
                        m.settings_shares_by({ name: l.createdBy || m.settings_shares_gone() }),
                        l.expiresAt ? m.share_link_expires({ date: formatDate(l.expiresAt) }) : m.share_expiry_never(),
                        l.hasPassword && m.share_link_has_password(),
                        shareUse(l),
                      ]}
                    />
                  </span>
                </div>
                <Button
                  size="sm"
                  variant="destructive"
                  disabled={revoke.isPending}
                  onClick={() => revoke.mutate({ params: { path: { id: l.id } } })}
                >
                  {m.common_disable()}
                </Button>
              </li>
            ))}
          </ul>
        ))}
      {revoke.isError && <p className="text-destructive">{errorMessage(revoke.error)}</p>}
    </section>
  );
}
